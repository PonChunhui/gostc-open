package service

import (
	"fmt"
	"io"
	"net/http"
	"time"

	v1 "github.com/fatedier/frp/pkg/config/v1"
	"gopkg.in/yaml.v3"
)

type TunnelConfig struct {
	Common v1.ClientCommonConfig
	STCP   v1.STCPVisitorConfig
	SUDP   v1.SUDPVisitorConfig
}

type P2PConfig struct {
	Common v1.ClientCommonConfig
	XTCP   v1.XTCPVisitorConfig
	STCP   v1.STCPVisitorConfig
}

// visitorRefreshInterval D3：visitor 周期重拉配置的间隔。隧道 failover 到备节点后，
// 访问端 visitor 需在一个刷新周期内重拉配置并重建，恢复连通（frp 内核会无限重试登录旧节点，
// 不会自行失败退出，故必须主动刷新）。
const visitorRefreshInterval = 60 * time.Second

// visitorHTTPClient D5：配置拉取使用带超时的 HTTP 客户端，避免默认 Client 无超时导致挂死。
var visitorHTTPClient = &http.Client{Timeout: 10 * time.Second}

// configSig 计算配置签名用于变更比对。对原始拉取配置（未注入本地 bind 参数）序列化，
// 同服务器配置签名稳定，serverAddr/visitor 关键参数变化时签名改变。
func configSig(v any) string {
	b, _ := yaml.Marshal(v)
	return string(b)
}

// readConfigResponse 校验配置拉取响应：非 200 或空 body 必须报错。
// 旧服务端出错时返回 200 空 body，YAML 解析空 body 得到零值配置且无错误，
// 会静默用空配置重建 visitor；此处显式拦截，刷新路径保持旧配置继续运行。
func readConfigResponse(response *http.Response) ([]byte, error) {
	defer response.Body.Close()
	bytes, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, err
	}
	if response.StatusCode != http.StatusOK {
		snippet := string(bytes)
		if len(snippet) > 200 {
			snippet = snippet[:200]
		}
		return nil, fmt.Errorf("配置拉取失败: HTTP %d: %s", response.StatusCode, snippet)
	}
	if len(bytes) == 0 {
		return nil, fmt.Errorf("配置拉取失败: 服务端返回空配置（HTTP 200）")
	}
	return bytes, nil
}