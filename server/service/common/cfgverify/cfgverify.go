// Package cfgverify 配置隧道（原生 FRPC/FRPS 配置）下发前静态校验。
//
// 副作用说明（横切约定）：
//   - frp 的 featuregate 是进程级全局状态（pkg/policy/featuregate.DefaultFeatureGates），
//     fork package/frpc.FromBytes 会调用 SetFromMap 污染全局——本包禁用 FromBytes，
//     直接 LoadClientConfig + ValidateAllClientConfig，并在进程级互斥锁内
//     snapshot → set → validate → restore，保证并发校验不竞态、用后恢复原值。
//   - 校验纯静态：不启动实例、不触碰网络、不修改任何持久化状态。
package cfgverify

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/fatedier/frp/package/frpc"
	"github.com/fatedier/frp/package/frps"
	"github.com/fatedier/frp/pkg/config"
	"github.com/fatedier/frp/pkg/config/v1/validation"
	"github.com/fatedier/frp/pkg/policy/featuregate"
	"github.com/fatedier/frp/pkg/policy/security"
	toml "github.com/pelletier/go-toml/v2"
	"go.uber.org/zap"
	"k8s.io/apimachinery/pkg/util/yaml"
	"server/global"
)

// MaxContentSize 校验内容上限（防解析 DoS）。
const MaxContentSize = 256 * 1024

// verifyTimeout 单次校验超时（内容已限长，解析正常毫秒级；超时兜底病理输入）。
const verifyTimeout = 10 * time.Second

// gateMu 串行化 featuregate 全局状态的 set/restore（面板进程内校验是唯一消费者）。
var gateMu sync.Mutex

// Error 单条校验错误。Line=0 表示无位置信息（全局/语义错误）。
type Error struct {
	Line    int    `json:"line"`
	Column  int    `json:"column"`
	Field   string `json:"field,omitempty"`
	Message string `json:"message"`
}

// Result 校验结果。Format: toml|ini|json|yaml。
type Result struct {
	OK       bool     `json:"ok"`
	Format   string   `json:"format"`
	Errors   []Error  `json:"errors"`
	Warnings []string `json:"warnings"`
}

func fail(format, msg string) Result {
	return Result{OK: false, Format: format, Errors: []Error{{Message: msg}}}
}

// Verify 校验 frpc/frps 原生配置内容（兼容 INI/TOML/YAML/JSON，与客户端 FromBytes 同路径）。
func Verify(cfgType, content string) Result {
	if cfgType != "frpc" && cfgType != "frps" {
		return fail("", "未知配置类型: "+cfgType)
	}
	if len(content) == 0 {
		return fail("", "配置内容为空")
	}
	if len(content) > MaxContentSize {
		return fail("", fmt.Sprintf("配置内容超过上限 %dKB", MaxContentSize/1024))
	}

	type outcome struct{ res Result }
	ch := make(chan outcome, 1)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				ch <- outcome{fail("", fmt.Sprintf("校验器内部错误: %v", r))}
			}
		}()
		ch <- outcome{verifyInner(cfgType, content)}
	}()
	select {
	case o := <-ch:
		return o.res
	case <-time.After(verifyTimeout):
		return fail("", "校验超时，请简化配置后重试")
	}
}

func verifyInner(cfgType, content string) Result {
	data := []byte(content)
	format := detectFormat(data)

	var res Result
	if cfgType == "frpc" {
		res = verifyFrpc(data, format)
	} else {
		res = verifyFrps(data, format)
	}
	res.Format = format

	// 场景化警告（不阻断）
	if cfgType == "frps" {
		res.Warnings = append(res.Warnings, "FRPS 配置会在客户端机器上开放监听端口，请确认端口用途与防火墙影响")
	}
	if format == "ini" {
		res.Warnings = append(res.Warnings, "INI 为 frp 旧版格式（已弃用），建议迁移到 TOML")
	}
	return res
}

func verifyFrpc(data []byte, format string) Result {
	gateMu.Lock()
	defer gateMu.Unlock()

	cfg, proxys, visitors, _, err := frpc.LoadClientConfig(data, false)
	if err != nil {
		return Result{Errors: []Error{locateError(err, data, format)}}
	}
	if len(cfg.FeatureGates) > 0 {
		// 精确快照：只记录本次请求将要改动的 gates 原值。
		// 不用 KnownFeatures 枚举——它返回装饰字符串（"Name=true|false (STAGE...)"）
		// 且跳过 GA 特性，无法直接用作 SetFromMap 的键。
		prev := make(map[string]bool, len(cfg.FeatureGates))
		for name := range cfg.FeatureGates {
			prev[name] = featuregate.Enabled(featuregate.Feature(name))
		}
		if err := featuregate.SetFromMap(cfg.FeatureGates); err != nil {
			// SetFromMap 出错时不落任何变更（原子），无需恢复。
			return Result{Errors: []Error{{Field: "featureGates", Message: err.Error()}}}
		}
		defer restoreGates(prev)
	}
	warning, err := validation.ValidateAllClientConfig(cfg, proxys, visitors, security.NewUnsafeFeatures(nil))
	res := collectWarning(warning)
	if err != nil {
		res.Errors = append(res.Errors, locateError(err, data, format))
	}
	if len(cfg.FeatureGates) > 0 {
		res.Warnings = append(res.Warnings, "配置启用了 featureGates 实验特性，上游不保证稳定性")
	}
	res.OK = len(res.Errors) == 0
	return res
}

func verifyFrps(data []byte, format string) Result {
	// frps 配置无 featureGates；与 frpc 共用一把锁，避免与 frpc 校验并发时读到中间态 gates。
	gateMu.Lock()
	defer gateMu.Unlock()

	cfg, _, err := frps.LoadServerConfig(data, false)
	if err != nil {
		return Result{Errors: []Error{locateError(err, data, format)}}
	}
	validator := validation.NewConfigValidator(security.NewUnsafeFeatures(nil))
	warning, err := validator.ValidateServerConfig(cfg)
	res := collectWarning(warning)
	if err != nil {
		res.Errors = append(res.Errors, locateError(err, data, format))
	}
	res.OK = len(res.Errors) == 0
	return res
}

func collectWarning(w validation.Warning) Result {
	res := Result{}
	if w != nil {
		res.Warnings = append(res.Warnings, w.Error())
	}
	return res
}

// locateError 尽量给出位置：TOML 语法错误取 go-toml DecodeError 的行列
// （字节加载无格式提示，上游不会自动附带，这里显式提取）；其余为全局错误 Line=0。
func locateError(err error, data []byte, format string) Error {
	e := Error{Message: err.Error()}
	var decErr *toml.DecodeError
	if errors.As(err, &decErr) {
		e.Line, e.Column = decErr.Position()
		return e
	}
	if format != "ini" && format != "json" {
		// LoadConfigure 对字节内容不带格式提示，TOML 语法错误可能以 YAML 解析错误形式返回；
		// 用原始内容再做一次纯 TOML 解析以提取真实行列。
		var v any
		if tomlErr := toml.Unmarshal(data, &v); tomlErr != nil {
			if errors.As(tomlErr, &decErr) {
				e.Line, e.Column = decErr.Position()
				e.Message = decErr.Error()
			}
		}
	}
	return e
}

func detectFormat(data []byte) string {
	if config.DetectLegacyINIFormat(data) {
		return "ini"
	}
	if yaml.IsJSONBuffer(data) {
		return "json"
	}
	var v any
	if err := toml.Unmarshal(data, &v); err == nil {
		return "toml"
	}
	// TOML 解析失败：能被 YAML 解析为结构化映射的按 YAML 报告；
	// 否则（YAML 也失败、或只解析出标量——坏 TOML 常被 YAML 当多行标量）
	// 按用户意图是 TOML 但存在语法错误处理，错误明细带行列。
	var y any
	if err := yaml.Unmarshal(data, &y); err == nil {
		if _, ok := y.(map[string]any); ok {
			return "yaml"
		}
	}
	return "toml"
}

// restoreGates 恢复本次校验改动过的 gates 原值。键刚被 SetFromMap 接受过，
// 恢复理论上必然成功；万一失败用出厂默认兜底，绝不把全局 gates 留在污染态。
func restoreGates(prev map[string]bool) {
	if err := featuregate.SetFromMap(prev); err != nil {
		fresh := featuregate.NewFeatureGate()
		defaults := make(map[string]bool)
		for _, display := range fresh.KnownFeatures() {
			// KnownFeatures 返回 "Name=true|false (STAGE - default=X)"，取 Name 与 default。
			name := display[:strings.Index(display, "=")]
			def := strings.HasSuffix(display, "default=true)")
			defaults[name] = def
		}
		if err2 := featuregate.SetFromMap(defaults); err2 != nil {
			global.Logger.Error("cfgverify: featuregate 恢复失败", zap.Error(err2))
		}
	}
}

// VerifyForSave 保存门禁：返回首个错误消息（空串=通过）。供 Create/Update 在 flag 开启时调用。
func VerifyForSave(cfgType, content string) string {
	res := Verify(cfgType, content)
	if res.OK {
		return ""
	}
	if len(res.Errors) > 0 {
		e := res.Errors[0]
		if e.Line > 0 {
			return fmt.Sprintf("配置校验失败（第 %d 行第 %d 列）: %s", e.Line, e.Column, e.Message)
		}
		return "配置校验失败: " + e.Message
	}
	return "配置校验失败"
}