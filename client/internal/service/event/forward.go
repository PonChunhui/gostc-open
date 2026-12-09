package event

import (
	"fmt"
	v1 "github.com/fatedier/frp/pkg/config/v1"
	"github.com/lesismal/arpc"
	"gostc-sub/internal/service/frpcmgr"
	"gostc-sub/pkg/keylock"
	"os"
	"strconv"
	"strings"
)

func ForwardHandle(client *arpc.Client, callback func(key, updateTag string), checkUpdate func(key, updateTag string) bool) {
	client.Handler.Handle("forward_config", func(c *arpc.Context) {
		var req ForwardConfig
		if err := c.Bind(&req); err != nil {
			_ = c.Write(err.Error())
			return
		}

		// B2：同 key 串行化，避免并发 Del/Set 触发二次 Stop panic
		mu := keylock.Get(req.Key)
		mu.Lock()
		defer mu.Unlock()

		if !checkUpdate(req.Key, req.UpdateTag) {
			_ = c.Write("success")
			return
		}

		// B1/B2/B3：自管 frpc 生命周期（先校验后拆旧 + 失败回滚 + 监管重启）
		if err := ApplyForward(req); err != nil {
			_ = c.Write(err.Error())
			return
		}
		// F：应用成功后持久化原始请求，供离线启动回放。
		CacheSave(req.Key, "forward", req)
		callback(req.Key, req.UpdateTag)
		_ = c.Write("success")
	})
}

// ApplyForward 构建并应用端口转发隧道（推送与离线回放共用）。
func ApplyForward(req ForwardConfig) error {
	var proxyCfgs []v1.ProxyConfigurer
	if req.TCP.Name != "" {
		proxyCfgs = append(proxyCfgs, req.TCP.To())
	}
	if req.UDP.Name != "" {
		proxyCfgs = append(proxyCfgs, req.UDP.To())
	}
	if req.TCPMux.Name != "" {
		proxyCfgs = append(proxyCfgs, req.TCPMux.To())
	}
	// 范围端口：展开为多个 TCP 代理（每个远端端口一个，名称唯一）
	if ports := parsePortRange(req.PortRange); len(ports) > 0 && req.TCP.Name != "" {
		for _, port := range ports {
			tcp := req.TCP
			tcp.TCPProxyConfig.RemotePort = port
			tcp.TCPProxyConfig.ProxyBaseConfig.Name = fmt.Sprintf("%s_range_%d", req.Key, port)
			proxyCfgs = append(proxyCfgs, tcp.To())
		}
	}
	req.BaseCfg.Transport.ProxyURL = os.Getenv("GOSTC_TRANSPORT_PROXY_URL")
	return frpcmgr.Apply(req.Key, frpcmgr.Config{Common: req.BaseCfg, ProxyCfgs: proxyCfgs})
}

// parsePortRange 解析 "8000-8010" 形式的范围端口；非法或超过 1000 个端口时返回 nil。
func parsePortRange(s string) []int {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	parts := strings.SplitN(s, "-", 2)
	if len(parts) != 2 {
		return nil
	}
	start, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
	end, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err1 != nil || err2 != nil || start <= 0 || end < start || end-start > 1000 {
		return nil
	}
	ports := make([]int, 0, end-start+1)
	for p := start; p <= end; p++ {
		ports = append(ports, p)
	}
	return ports
}
