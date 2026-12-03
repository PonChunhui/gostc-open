package service

import (
	"crypto/tls"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fatedier/golib/log"
	"github.com/lesismal/arpc"
	"github.com/radovskyb/watcher"
	"gostc-sub/gui/global"
)

// CertBasePath E3：证书目录根路径注入点。为空时回退 gui/global.BasePath（GUI 模式）；
// CLI/服务模式可显式设置以统一路径语义，避免对 GUI 全局变量的隐式依赖。
var CertBasePath string

func certWatcher(client *arpc.Client) (done func()) {
	base := CertBasePath
	if base == "" {
		base = global.BasePath
	}
	certpath, _ := filepath.Abs(base + "/data/certs")
	_ = os.MkdirAll(certpath, 0755)

	stop := make(chan struct{})
	var debounceMu sync.Mutex
	debounce := make(map[string]*time.Timer)

	// 校验并上传单个域名证书。
	uploadCert := func(domain, dir string) {
		certFile := dir + "/cert.pem"
		keyFile := dir + "/cert.key"
		certStat, err := os.Stat(certFile)
		if err != nil || certStat.IsDir() {
			return
		}
		keyStat, err := os.Stat(keyFile)
		if err != nil || keyStat.IsDir() {
			return
		}
		if certStat.Size() > 1024*128 || keyStat.Size() > 1024*128 {
			log.Warn("the file size exceeds 128KB")
			return
		}
		certFileBytes, err := os.ReadFile(certFile)
		if err != nil {
			return
		}
		keyFileBytes, err := os.ReadFile(keyFile)
		if err != nil {
			return
		}
		if _, err := tls.X509KeyPair(certFileBytes, keyFileBytes); err != nil {
			log.Warn("certificate verification failed.", err)
			return
		}
		var reply string
		if err := client.Call("rpc/client/host_set_domain_certs", map[string]string{
			"domain": domain,
			"cert":   string(certFileBytes),
			"key":    string(keyFileBytes),
		}, &reply, time.Second*10); err != nil {
			log.Warn("failed to upload certificate.", domain, certFile, keyFile)
			return
		}
		if reply != "success" {
			log.Warn("failed to upload certificate.", domain, reply)
		}
	}
	// E3：事件驱动防抖，合并同一域名的连续写入，避免频繁重复上传。
	scheduleUpload := func(domain, dir string) {
		debounceMu.Lock()
		defer debounceMu.Unlock()
		if t := debounce[domain]; t != nil {
			t.Stop()
		}
		debounce[domain] = time.AfterFunc(time.Second, func() {
			uploadCert(domain, dir)
		})
	}

	// E3：watcher 出错记日志并退避重建（不再静默退出）；启动结果同步判定，消除原 err 竞态。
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
			w.FilterOps(watcher.Create, watcher.Write, watcher.Rename, watcher.Chmod, watcher.Move)
			if err := w.AddRecursive(certpath); err != nil {
				log.Warn("watcher certificate directory failed", err)
			}
			if err := w.Start(time.Second); err != nil {
				log.Warn("watcher certificate directory failed", err)
				select {
				case <-stop:
					return
				case <-time.After(backoff):
				}
				if backoff < 30*time.Second {
					backoff *= 2
				}
				continue
			}
			log.Info("watcher certificate directory success")

			restart := false
			for !restart {
				select {
				case <-stop:
					w.Close()
					return
				case e := <-w.Event:
					if e.Path == certpath {
						continue
					}
					if len(strings.Split(e.Name(), "/")) > 1 {
						continue
					}
					scheduleUpload(e.Name(), e.Path)
					backoff = time.Second
				case err := <-w.Error:
					log.Warn("watcher certificate error, rebuilding", err)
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

	done = func() {
		close(stop)
	}
	return done
}