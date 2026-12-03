package service

import (
	"errors"
	"github.com/SianHH/frp-package/package"
	"github.com/SianHH/frp-package/package/frpc"
	v1 "github.com/SianHH/frp-package/pkg/config/v1"
	"gopkg.in/yaml.v3"
	"gostc-sub/internal/common"
	service2 "gostc-sub/internal/service"
	"io"
	"os"
	"time"
)

type P2P struct {
	key      string
	generate common.GenerateUrl
	bindPort int
	bindAddr string
	core     service.Service
	stopFunc func()
}

func NewP2P(url common.GenerateUrl, key, bindAddr string, bindPort int) *P2P {
	return &P2P{
		key:      key,
		generate: url,
		bindPort: bindPort,
		bindAddr: bindAddr,
	}
}

func (svc *P2P) Start() error {
	if service2.State.Get(svc.key) {
		return errors.New("P2P隧道已在运行中")
	}
	// D4：State 必须在 goroutine 内、run 之前置位——否则首轮 run 快速失败时
	// 重试循环因 State 尚未置位而直接退出，visitor 永不重试。
	// 首轮结果经 channel 传递，避免命名返回值 err 的数据竞态。
	firstResult := make(chan error, 1)
	go func() {
		service2.State.Set(svc.key, true)
		err := svc.run()
		firstResult <- err
		for service2.State.Get(svc.key) {
			if err := svc.run(); err != nil {
				common.Logger.AddLog("client", svc.key+"P2P隧道异常停止，等待5秒重试，err:"+err.Error())
				time.Sleep(time.Second * 5)
			}
		}
	}()
	select {
	case err := <-firstResult:
		return err
	case <-time.After(time.Second * 2):
		return nil
	}
}

func (svc *P2P) Stop() {
	service2.State.Set(svc.key, false)
	svc.stopCore()
}

func (svc *P2P) IsRunning() bool {
	return service2.State.Get(svc.key)
}

func (svc *P2P) run() (err error) {
	if svc.key == "" {
		return errors.New("please entry key")
	}
	url := svc.generate.HttpUrl() + "/api/v1/public/frp/visitorP2P?key=" + svc.key
	config, err := svc.loadConfig(url)
	if err != nil {
		return err
	}
	lastSig := configSig(config)
	if err := svc.startCore(config); err != nil {
		return err
	}
	// D3：周期重拉配置并与当前比对，serverAddr/关键参数变化（如节点 failover）则重建 visitor；
	// 拉取失败保持旧配置继续运行。每秒轮询运行态以便 Stop 后及时退出。
	poll := time.NewTicker(time.Second)
	refresh := time.NewTicker(visitorRefreshInterval)
	defer poll.Stop()
	defer refresh.Stop()
	for service2.State.Get(svc.key) {
		select {
		case <-poll.C:
			// 仅用于及时复查运行态
		case <-refresh.C:
			newConfig, err := svc.loadConfig(url)
			if err != nil {
				common.Logger.AddLog("client", svc.key+"P2P隧道刷新配置失败，保持旧配置，err:"+err.Error())
				continue
			}
			newSig := configSig(newConfig)
			if newSig != lastSig {
				common.Logger.AddLog("client", svc.key+"P2P隧道配置变更（如节点转移），重建 visitor")
				svc.stopCore()
				if err := svc.startCore(newConfig); err != nil {
					common.Logger.AddLog("client", svc.key+"P2P隧道重建失败，err:"+err.Error())
				}
				lastSig = newSig
			}
		}
	}
	return nil
}

// startCore 由配置构建并启动 visitor frpc 实例。
func (svc *P2P) startCore(config P2PConfig) error {
	var visitorCfgs []v1.VisitorConfigurer
	if config.STCP.Name != "" {
		config.STCP.Plugin = v1.TypedVisitorPluginOptions{}
		visitorCfgs = append(visitorCfgs, &config.STCP)
	}
	if config.XTCP.Name != "" {
		config.XTCP.BindAddr = svc.bindAddr
		config.XTCP.BindPort = svc.bindPort
		config.XTCP.Plugin = v1.TypedVisitorPluginOptions{}
		visitorCfgs = append(visitorCfgs, &config.XTCP)
	}
	config.Common.Transport.ProxyURL = os.Getenv("GOSTC_TRANSPORT_PROXY_URL")
	core, err := frpc.NewService(config.Common, nil, visitorCfgs)
	if err != nil {
		return err
	}
	if err := core.Start(); err != nil {
		return err
	}
	svc.core = core
	svc.stopFunc = func() { core.Stop() }
	return nil
}

func (svc *P2P) stopCore() {
	if svc.stopFunc != nil {
		svc.stopFunc()
		svc.stopFunc = nil
	}
	svc.core = nil
}

func (svc *P2P) loadConfig(url string) (result P2PConfig, err error) {
	response, err := visitorHTTPClient.Get(url)
	if err != nil {
		return result, err
	}
	defer response.Body.Close()
	bytes, err := io.ReadAll(response.Body)
	if err != nil {
		return result, err
	}
	err = yaml.Unmarshal(bytes, &result)
	return result, err
}