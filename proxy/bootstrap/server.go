package bootstrap

import (
	"net"
	"proxy/global"
	"proxy/pkg/proxy"
	"proxy/pkg/review"
	"proxy/pkg/utils"
	"proxy/service"

	"go.uber.org/zap"
)

func InitServer() {
	// 隧道审查镜像：无 review 段/enable=false/addr 空＝不启动；Release 时 Close（幂等）。
	review.SetLogger(global.Logger)
	review.Init(global.Config.Review)
	releaseFunc = append(releaseFunc, review.Close)

	httpListen, httpPort, _ := net.SplitHostPort(global.Config.HTTPAddr)
	httpsListen, httpsPort, _ := net.SplitHostPort(global.Config.HTTPSAddr)

	var listen = ""
	if httpListen != "" {
		listen = httpListen
	} else {
		listen = httpsListen
	}

	var err error
	global.Proxy, err = proxy.NewProxy(proxy.ProxyConfig{
		Listen:           listen,
		HttpPort:         utils.StrMustInt(httpPort),
		HttpsPort:        utils.StrMustInt(httpsPort),
		AutoCertCacheDir: global.BASE_PATH + "/data/autocert",
		HTTP3:            global.Config.HTTP3,
	})
	if err != nil {
		Release()
		global.Logger.Fatal("init proxy error", zap.Error(err))
	}
	if err := global.Proxy.Start(); err != nil {
		Release()
		global.Logger.Fatal("start proxy error", zap.Error(err))
	}
	releaseFunc = append(releaseFunc, func() {
		global.Proxy.Stop()
	})

	service.UpdateHttpProxy(*global.Config)
}
