package pluginproxy

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
)

const (
	opLogin       = "Login"
	opNewProxy    = "NewProxy"
	opCloseProxy  = "CloseProxy"
	opPing        = "Ping"
	opNewWorkConn = "NewWorkConn"
	opNewUserConn = "NewUserConn"
)

// pluginRequest 是 frp HTTP 插件的请求信封。
type pluginRequest struct {
	Version string          `json:"version"`
	Op      string          `json:"op"`
	Content json.RawMessage `json:"content"`
}

// contentFields 覆盖各 op 需要的最小字段集合。
// Login 的凭据在 content.metas；其余 op 的登录身份在 content.user.metas，
// NewProxy 的面板鉴权凭据在 content.metas（与面板实现保持一致，见评审 M1）。
type contentFields struct {
	Metas     map[string]string `json:"metas"`
	ProxyName string            `json:"proxy_name"`
	User      struct {
		Metas map[string]string `json:"metas"`
		RunID string            `json:"run_id"`
	} `json:"user"`
}

// requestIdentity 一次插件请求的缓存身份。
type requestIdentity struct {
	id       [sha256.Size]byte
	ok       bool
	userID   [sha256.Size]byte
	userIDOK bool
	proxy    string
	content  json.RawMessage
}

// parseResponse 解析面板响应，并校验它是三种真实形态之一：
//   - {"reject":false,"unchange":true}
//   - {"unchange":false,"content":{...}}
//   - {"reject":true,"reject_reason":"..."}
//
// 注意：面板的 change() 响应没有 reject 字段，不能要求 reject 必须存在（评审 B1）。
type pluginResponse struct {
	Reject       bool            `json:"reject"`
	RejectReason string          `json:"reject_reason"`
	Unchange     bool            `json:"unchange"`
	Content      json.RawMessage `json:"content"`
}

func parseResponse(body []byte) (pluginResponse, error) {
	var r pluginResponse
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(body, &keys); err != nil {
		return r, err
	}
	if _, ok := keys["reject"]; !ok {
		if _, ok := keys["unchange"]; !ok {
			return r, errors.New("plugin response missing reject/unchange")
		}
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return r, err
	}
	if !r.Reject && !r.Unchange && len(r.Content) == 0 {
		return r, errors.New("plugin response has no decision/content")
	}
	return r, nil
}

func parseContent(raw json.RawMessage) (contentFields, error) {
	var c contentFields
	if len(raw) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return c, nil
	}
	if err := json.Unmarshal(raw, &c); err != nil {
		return c, err
	}
	return c, nil
}

func hashIdentity(user, password string) ([sha256.Size]byte, bool) {
	if user == "" || password == "" {
		return [sha256.Size]byte{}, false
	}
	return sha256.Sum256([]byte(user + "\x00" + password)), true
}

func hashRunID(runID string) ([sha256.Size]byte, bool) {
	if runID == "" {
		return [sha256.Size]byte{}, false
	}
	return sha256.Sum256([]byte("run:" + runID)), true
}

func identityFromMetas(metas map[string]string) ([sha256.Size]byte, bool) {
	if len(metas) == 0 {
		return [sha256.Size]byte{}, false
	}
	return hashIdentity(metas["user"], metas["password"])
}

// parseRequestIdentity 逐 op 对齐面板的身份来源。
func parseRequestIdentity(op string, content json.RawMessage) requestIdentity {
	out := requestIdentity{content: content}
	c, err := parseContent(content)
	if err != nil {
		return out
	}
	out.proxy = c.ProxyName
	switch op {
	case opLogin:
		out.id, out.ok = identityFromMetas(c.Metas)
	case opNewProxy:
		// 面板 NewProxy 用顶层 metas 鉴权；缺失时回退登录身份/run_id（兼容 SSH 网关）。
		if id, ok := identityFromMetas(c.Metas); ok {
			out.id, out.ok = id, true
		} else if id, ok := identityFromMetas(c.User.Metas); ok {
			out.id, out.ok = id, true
		} else if id, ok := hashRunID(c.User.RunID); ok {
			out.id, out.ok = id, true
		}
		if id, ok := identityFromMetas(c.User.Metas); ok {
			out.userID, out.userIDOK = id, true
		} else if id, ok := hashRunID(c.User.RunID); ok {
			out.userID, out.userIDOK = id, true
		}
	case opNewWorkConn, opNewUserConn, opCloseProxy:
		if id, ok := identityFromMetas(c.User.Metas); ok {
			out.id, out.ok = id, true
		} else if id, ok := hashRunID(c.User.RunID); ok {
			out.id, out.ok = id, true
		}
	}
	return out
}

// shouldInvalidate 按面板 reject_reason 判断是否需要清该隧道的缓存。
// "reject connection" 是单连接 IP 准入拒绝（NewUserConn），不代表隧道失效（评审 B2）。
func shouldInvalidate(op, reason string) bool {
	if op == opNewUserConn && strings.EqualFold(strings.TrimSpace(reason), "reject connection") {
		return false
	}
	return true
}

// sensitiveKeys 永不进入缓存值的键：避免明文凭据与敏感字段被保存。
var sensitiveKeys = map[string]struct{}{
	"metas":    {},
	"user":     {},
	"password": {},
	"run_id":   {},
}

// topLevelDiff 计算响应相对请求的顶层差异字段（仅响应侧新增/变化的字段）。
// 请求/响应均按 map[string]json.RawMessage 解析，敏感键直接跳过。
func topLevelDiff(reqContent, respContent json.RawMessage) (map[string]json.RawMessage, error) {
	if len(respContent) == 0 {
		return nil, nil
	}
	var respMap map[string]json.RawMessage
	if err := json.Unmarshal(respContent, &respMap); err != nil {
		return nil, err
	}
	reqMap := map[string]json.RawMessage{}
	if len(reqContent) > 0 {
		// 请求解析失败时按空对象处理：宁可多存差异字段，也不丢面板改写。
		_ = json.Unmarshal(reqContent, &reqMap)
	}
	out := make(map[string]json.RawMessage)
	for k, rv := range respMap {
		if _, sensitive := sensitiveKeys[k]; sensitive {
			continue
		}
		if pv, ok := reqMap[k]; ok && jsonValueEqual(pv, rv) {
			continue
		}
		out[k] = append(json.RawMessage(nil), rv...)
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

func jsonValueEqual(a, b json.RawMessage) bool {
	var av, bv any
	if err := json.Unmarshal(a, &av); err != nil {
		return bytes.Equal(a, b)
	}
	if err := json.Unmarshal(b, &bv); err != nil {
		return bytes.Equal(a, b)
	}
	return reflect.DeepEqual(av, bv)
}

// mergeContent 把缓存的差异字段合并到当前请求 content 上。
func mergeContent(reqContent json.RawMessage, mutation map[string]json.RawMessage) (json.RawMessage, error) {
	m := make(map[string]json.RawMessage)
	if len(reqContent) > 0 {
		if err := json.Unmarshal(reqContent, &m); err != nil {
			return nil, err
		}
	}
	for k, v := range mutation {
		m[k] = v
	}
	return json.Marshal(m)
}

var successJSON = []byte(`{"reject":false,"unchange":true}`)

func rejectJSON(reason string) []byte {
	if reason == "" {
		reason = "panel unavailable"
	}
	b, _ := json.Marshal(map[string]any{"reject": true, "reject_reason": reason})
	return b
}

func changedJSON(content json.RawMessage) []byte {
	b, _ := json.Marshal(map[string]any{"reject": false, "unchange": false, "content": content})
	return b
}
