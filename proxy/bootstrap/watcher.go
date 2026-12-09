package bootstrap

import (
	"os"
	"sync"
	"time"

	"proxy/configs"
	"proxy/global"
	"proxy/pkg/review"
	"proxy/service"

	"github.com/radovskyb/watcher"
	"go.uber.org/zap"
	"gopkg.in/yaml.v3"
)

func InitWatcher() {
	configFilePath := global.BASE_PATH + "/data/config.yaml"
	const delay = 3 * time.Second // 防抖：避免反复写入导致配置遗漏

	var (
		timerMu    sync.Mutex
		delayTimer *time.Timer
		reloadMu   sync.Mutex
		stop       = make(chan struct{})
	)

	// 读取并应用配置；读取/解析失败保留旧配置（原有正确行为，保留）。
	reload := func() {
		reloadMu.Lock()
		defer reloadMu.Unlock()
		configFileBytes, err := os.ReadFile(configFilePath)
		if err != nil {
			global.Logger.Error("read new config fail", zap.String("path", configFilePath), zap.Error(err))
			return
		}
		var newConfig = configs.Config{}
		if err := yaml.Unmarshal(configFileBytes, &newConfig); err != nil {
			global.Logger.Error("unmarshal new config fail", zap.String("path", configFilePath), zap.Error(err))
			return
		}
		global.Config = &newConfig
		service.UpdateHttpProxy(*global.Config)
		review.Update(global.Config.Review) // 隧道审查镜像热更新，与路由更新同处
		global.Logger.Info("reload onebox-agent config success")
	}
	scheduleReload := func() {
		timerMu.Lock()
		defer timerMu.Unlock()
		if delayTimer != nil {
			delayTimer.Stop()
		}
		delayTimer = time.AfterFunc(delay, reload)
	}

	// E1：watcher 出错不再静默 return，而是记日志并退避重建，保证热加载长期可用。
	go func() {
		backoff := time.Second
		for {
			select {
			case <-stop:
				return
			default:
			}
			w := watcher.New()
			w.SetMaxEvents(1)
			w.FilterOps(watcher.Write)
			if err := w.Add(configFilePath); err != nil {
				global.Logger.Warn("watcher config file failed", zap.Error(err))
			}
			if err := w.Start(time.Second); err != nil {
				global.Logger.Warn("watcher config file failed", zap.Error(err))
			}
			global.Logger.Info("watcher config file success")

			restart := false
			for !restart {
				select {
				case <-stop:
					w.Close()
					return
				case <-w.Event:
					global.Logger.Info("watch config reload", zap.String("path", configFilePath))
					scheduleReload()
					backoff = time.Second
				case err := <-w.Error:
					global.Logger.Error("watcher error, rebuilding", zap.Error(err))
					restart = true
				case <-w.Closed:
					restart = true
				}
			}
			w.Close()
			select {
			case <-stop:
				return
			case <-time.After(backoff):
			}
			if backoff < 30*time.Second {
				backoff *= 2
			}
		}
	}()

	// E1：兜底每 30s 比对配置文件 mtime，watcher 失效时仍能触发防抖重载。
	go func() {
		var lastMod time.Time
		if fi, err := os.Stat(configFilePath); err == nil {
			lastMod = fi.ModTime()
		}
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				fi, err := os.Stat(configFilePath)
				if err != nil {
					continue
				}
				if !fi.ModTime().Equal(lastMod) {
					lastMod = fi.ModTime()
					scheduleReload()
				}
			}
		}
	}()

	releaseFunc = append(releaseFunc, func() {
		close(stop)
	})
}