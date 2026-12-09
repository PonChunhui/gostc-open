package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"

	service2 "github.com/fatedier/frp/package"
	"github.com/energye/systray"
	"gostc-sub/gui/global"
	"gostc-sub/gui/registry"
	"gostc-sub/gui/window"
	"gostc-sub/internal/common"
	"gostc-sub/internal/updater"
	"gostc-sub/webui/backend/bootstrap"
	_ "gostc-sub/webui/backend/router"
	_ "gostc-sub/webui/backend/todo"
)

// tray-only 模式：仅作为用户会话托盘前端附着到已运行的 CLI 服务 webui，
// 不启动自身 bootstrap/webui/客户端（数据面与特权仍在 SYSTEM 服务）。
// 解决「CLI 服务形态安装后右下角无托盘图标」。
var (
	trayOnly     = flag.Bool("tray-only", false, "仅托盘模式：附着到已运行客户端的本地管理页，不启动自身服务")
	trayWebuiURL = flag.String("webui-url", "http://127.0.0.1:18080", "托盘模式打开的本地管理页地址")
)

func main() {
	flag.Parse()
	if *trayOnly {
		systray.Run(onTrayReady, onTrayExit)
		return
	}
	systray.Run(onReady, onExit)
}

// onTrayReady 托盘-only：图标 + 打开管理页 + 退出托盘（不影响后台服务）。
func onTrayReady() {
	systray.SetIcon(trayIcon)
	systray.SetTitle("GOSTC")
	systray.SetTooltip("GOSTC 客户端（托盘） " + common.VERSION)
	systray.SetOnClick(func(menu systray.IMenu) {
		openTrayURL(*trayWebuiURL + "/home")
	})
	systray.SetOnRClick(func(menu systray.IMenu) {
		_ = menu.ShowMenu()
	})
	mOpen := systray.AddMenuItem("打开管理界面", "在浏览器打开本地管理页")
	mOpen.Click(func() {
		openTrayURL(*trayWebuiURL + "/home")
	})
	mQuit := systray.AddMenuItem("退出托盘", "仅退出托盘图标，后台服务继续运行")
	mQuit.Click(func() {
		systray.Quit()
	})
}

func onTrayExit() {}

// openTrayURL 用系统默认浏览器打开管理页。
func openTrayURL(url string) {
	_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}

func onReady() {
	moveWebuiCfgDir(global.BasePath, global.BasePath+"/data") // 移动旧配置文件内容
	global.BasePath = global.BasePath + "/data"
	if err := global.LoadConfig(global.BasePath + "/config.yaml"); err != nil {
		log.Fatalln(err)
	}

	bootstrap.InitLogger()
	bootstrap.InitFS(global.BasePath)
	bootstrap.InitTodo()
	bootstrap.InitTask()
	bootstrap.InitRouter()
	_ = bootstrap.StartServer(global.Config.Address)

	systray.SetIcon(trayIcon)
	systray.SetTitle("GOSTC")
	systray.SetTooltip("GOSTC GUI " + common.VERSION)
	systray.SetOnClick(func(menu systray.IMenu) {
		window.ShowMain()
	})
	systray.SetOnRClick(func(menu systray.IMenu) {
		_ = menu.ShowMenu()
	})

	mRegistry := systray.AddMenuItem("开机自启", "设置开机自启动")
	if registry.Registered() {
		mRegistry.Check()
	}
	mRegistry.Click(func() {
		if mRegistry.Checked() {
			registry.UnRegister()
			mRegistry.Uncheck()
		} else {
			if err := registry.Register(); err == nil {
				mRegistry.Check()
			} else {
				fmt.Println(err)
			}
		}
	})

	mMain := systray.AddMenuItem("打开管理界面", "打开内嵌管理窗口")
	mMain.Click(func() {
		window.ShowMain()
	})

	mSettings := systray.AddMenuItem("监听设置", "修改本地Web服务监听地址")
	mSettings.Click(func() {
		window.ShowSettings()
	})

	mUpdateCheck := systray.AddMenuItem("检查更新", "检查客户端新版本")
	mUpdateApply := systray.AddMenuItem("升级到新版本", "下载并安装新版本")
	mUpdateApply.Hide()
	mUpdateCheck.Click(func() {
		info, err := updater.CheckNow()
		if err != nil {
			systray.SetTooltip("检查更新失败: " + err.Error())
			return
		}
		if info == nil {
			systray.SetTooltip("已是最新版本 " + common.VERSION)
			mUpdateApply.Hide()
			return
		}
		mUpdateApply.SetTitle("升级到 " + info.Version)
		mUpdateApply.Show()
		systray.SetTooltip("发现新版本 " + info.Version)
	})
	mUpdateApply.Click(func() {
		if err := updater.ApplyNow(); err != nil {
			systray.SetTooltip("升级失败: " + err.Error())
		}
	})

	mQuit := systray.AddMenuItem("退出", "彻底退出程序")
	mQuit.Click(func() {
		systray.Quit()
	})

	// 后台自更新（notify 模式发现新版本时点亮托盘升级菜单）
	updater.Start(updater.Options{
		DataDir:  global.BasePath,
		PanelURL: common.NewGenerateUrl(true, "gostc.shop").HttpUrl(),
		Current:  common.VERSION,
		Notify: func(info updater.Info) {
			mUpdateApply.SetTitle("升级到 " + info.Version)
			mUpdateApply.Show()
			systray.SetTooltip("发现新版本 " + info.Version)
		},
		Log: func(msg string) { common.Logger.AddLog("update", msg) },
	})

	window.ShowMain()
}

func onExit() {
	window.CloseMain()
	window.CloseSettings()
	bootstrap.Release()
	service2.Range(func(key string, value service2.Service) {
		value.Stop()
	})
	fmt.Println("onExit")
}

func moveWebuiCfgDir(basePath string, targetPath string) {
	_ = os.MkdirAll(targetPath, 0755)
	if cfgData, err := os.ReadFile(basePath + "/config.yaml"); err == nil {
		if err = os.WriteFile(targetPath+"/config.yaml", cfgData, 0644); err == nil {
			_ = os.Remove(basePath + "/config.yaml")
		}
	}
	if cfgData, err := os.ReadFile(basePath + "/client.json"); err == nil {
		if err = os.WriteFile(targetPath+"/client.json", cfgData, 0644); err == nil {
			_ = os.Remove(basePath + "/client.json")
		}
	}
	if cfgData, err := os.ReadFile(basePath + "/tunnel.json"); err == nil {
		if err = os.WriteFile(targetPath+"/tunnel.json", cfgData, 0644); err == nil {
			_ = os.Remove(basePath + "/tunnel.json")
		}
	}
	if cfgData, err := os.ReadFile(basePath + "/p2p.json"); err == nil {
		if err = os.WriteFile(targetPath+"/p2p.json", cfgData, 0644); err == nil {
			_ = os.Remove(basePath + "/p2p.json")
		}
	}
}
