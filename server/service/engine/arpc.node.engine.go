package engine

import (
	"errors"
	"fmt"
	v1 "github.com/fatedier/frp/pkg/config/v1"
	"github.com/lesismal/arpc"
	"go.uber.org/zap"
	"path/filepath"
	"server/global"
	"server/model"
	"server/pkg/utils"
	"server/repository/cache"
	"server/repository/query"
	"time"
)

func NewARpcNodeEngine(code, ip string, client *arpc.Client) *ARpcNodeEngine {
	return &ARpcNodeEngine{
		code:   code,
		ip:     ip,
		client: client,
	}
}

type ARpcNodeEngine struct {
	code   string
	ip     string
	client *arpc.Client
}

func (e *ARpcNodeEngine) IsRunning() bool {
	return e.client.CheckState() == nil
}

func (e *ARpcNodeEngine) PortCheck(tx *query.Query, ip, port string) error {
	var relay string
	if err := e.client.Call("port_check", port, &relay, time.Second*5); err != nil {
		return err
	}
	if relay != "success" {
		return errors.New(relay)
	}
	return nil
}

func (e *ARpcNodeEngine) Config(tx *query.Query) error {
	node, err := tx.GostNode.Where(tx.GostNode.Code.Eq(e.code)).First()
	if err != nil {
		return err
	}

	var gostCfg model.SystemConfigGost
	cache.GetSystemConfigGost(&gostCfg)

	_, serverPort := node.GetOriginAddress()
	var data = ServerConfig{
		UpdateTag: nodeConfigTag(node.UpdatedAt, gostCfg.Custom404Page),
		Key:       node.Code,
		ServerConfig: v1.ServerConfig{
			Auth: v1.AuthServerConfig{
				Token: node.Code,
			},
			BindAddr:              "0.0.0.0",
			BindPort:              serverPort,
			KCPBindPort:           0,
			QUICBindPort:          0,
			ProxyBindAddr:         "",
			VhostHTTPPort:         utils.StrMustInt(node.HttpPort),
			VhostHTTPTimeout:      0,
			VhostHTTPSPort:        0,
			TCPMuxHTTPConnectPort: 0,     // 复用器（tcpmux/httpconnect）能力已移除，保持 0 不开启 tcpmux 监听
			TCPMuxPassthrough:     false, // 同上，不启用透传
			SubDomainHost:         "",
			SSHTunnelGateway:      sshGatewayConfig(*node),
			WebServer:             v1.WebServerConfig{},
			EnablePrometheus:      false,
			// D：frp 0.72 独立监控端点。Port=0 时 frps 不启动该监听；
			// 开启时绑定 0.0.0.0 供平台远程抓取，/metrics 由 User/Password 保护。
			MetricsServer: v1.MetricsServerConfig{
				Addr:     "0.0.0.0",
				Port:     node.MetricsPort,
				User:     node.MetricsUser,
				Password: node.MetricsPassword,
			},
			Log: v1.LogConfig{},
			Transport: v1.ServerTransportConfig{
				MaxPoolCount: int64(node.MaxPoolCount),
			},
			HTTPPlugins: []v1.HTTPPluginOptions{
				{
					Name:      "login-plugins",
					Addr:      "",
					Path:      "/api/v1/public/frp/login",
					Ops:       []string{"Login"},
					TLSVerify: true,
				},
				{
					Name:      "newProxy-plugins",
					Addr:      "",
					Path:      "/api/v1/public/frp/newProxy",
					Ops:       []string{"NewProxy"},
					TLSVerify: true,
				},
				{
					Name:      "closeProxy-plugins",
					Addr:      "",
					Path:      "/api/v1/public/frp/closeProxy",
					Ops:       []string{"CloseProxy"},
					TLSVerify: true,
				},
				{
					Name:      "ping-plugins",
					Addr:      "",
					Path:      "/api/v1/public/frp/ping",
					Ops:       []string{"Ping"},
					TLSVerify: true,
				},
				{
					Name:      "newWorkConn-plugins",
					Addr:      "",
					Path:      "/api/v1/public/frp/newWorkConn",
					Ops:       []string{"NewWorkConn"},
					TLSVerify: true,
				},
				{
					Name:      "newUserConn-plugins",
					Addr:      "",
					Path:      "/api/v1/public/frp/newUserConn",
					Ops:       []string{"NewUserConn"},
					TLSVerify: true,
				},
			},
		},
	}
	// 自定义404页面：平台配置非空时下发文件路径+HTML内容，节点写盘后frps按请求重读。
	if gostCfg.Custom404Page != "" {
		data.ServerConfig.Custom404Page = filepath.Join("data", "custom_404.html")
		data.Custom404Content = gostCfg.Custom404Page
	}
	switch node.Protocol {
	case "quic":
		data.ServerConfig.BindPort = serverPort
		data.ServerConfig.QUICBindPort = serverPort
		data.ServerConfig.KCPBindPort = 0
	case "kcp":
		data.ServerConfig.BindPort = serverPort
		data.ServerConfig.KCPBindPort = serverPort
		data.ServerConfig.QUICBindPort = 0
	}

	retryPush("node", e.code, func() error {
		var relay string
		if err := e.client.Call("server_config", data, &relay, time.Second*30); err != nil {
			global.Logger.Error("send message fail", zap.Error(err))
			return err
		}
		if relay != "success" {
			global.Logger.Error("send message fail", zap.String("relay", relay))
			return relayErr(relay)
		}
		return nil
	})
	return nil
}

func (e *ARpcNodeEngine) Ingress(tx *query.Query) error {
	return nil
}

// sshGatewayConfig G：SSH 隧道网关。启用时 frps 自动生成主机密钥（data/ssh_host_key）；
// 不配置 authorizedKeysFile → ssh 层无密钥认证，frp 核心强制 token 校验（=节点 Code），
// 隧道级授权由 NewProxy 插件执行（--metadatas 凭据 + 代理名 <隧道Code>_ 前缀约定）。
func sshGatewayConfig(node model.GostNode) v1.SSHTunnelGateway {
	if node.SshGateway != 1 || node.SshPort <= 0 {
		return v1.SSHTunnelGateway{}
	}
	return v1.SSHTunnelGateway{
		BindPort:              node.SshPort,
		AutoGenPrivateKeyPath: filepath.Join("data", "ssh_host_key"),
	}
}

func (e *ARpcNodeEngine) CustomDomain(tx *query.Query, domain, cert, key string, forceHttps int) error {
	node, err := tx.GostNode.Where(tx.GostNode.Code.Eq(e.code)).First()
	if err != nil {
		return err
	}

	var data = ServerDomain{
		Domain:     domain,
		Target:     fmt.Sprintf("http://127.0.0.1:%s", node.HttpPort),
		Cert:       cert,
		Key:        key,
		ForceHttps: forceHttps,
	}
	retryPush("node", e.code, func() error {
		var relay string
		if err := e.client.Call("server_domain_config", data, &relay, time.Second*30); err != nil {
			global.Logger.Error("send message fail", zap.Error(err))
			return err
		}
		if relay != "success" {
			global.Logger.Error("send message fail", zap.String("relay", relay))
			return relayErr(relay)
		}
		return nil
	})
	return nil
}

func (e *ARpcNodeEngine) RemoveDomain(tx *query.Query, domain string, purgeCert bool) error {
	var data = ServerDomainRemove{Domain: domain, PurgeCert: purgeCert}
	retryPush("node", e.code, func() error {
		var relay string
		if err := e.client.Call("server_domain_remove", data, &relay, time.Second*30); err != nil {
			global.Logger.Error("send message fail", zap.Error(err))
			return err
		}
		if relay != "success" {
			global.Logger.Error("send message fail", zap.String("relay", relay))
			return relayErr(relay)
		}
		return nil
	})
	return nil
}

type ServerDomainRemove struct {
	Domain    string `json:"domain"`
	PurgeCert bool   `json:"purgeCert"`
}

func (e *ARpcNodeEngine) Stop(msg string) {
	_ = e.client.CallAsync("stop", msg, func(c *arpc.Context, err error) {

	}, time.Second*30)
}
