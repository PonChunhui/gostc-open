package service

import (
	"testing"

	"server/model"
	"server/repository/cache"
)

func gostReqFixture() GostReq {
	return GostReq{
		Version:     "v1.0.0",
		FuncWeb:     "1",
		FuncForward: "1",
		FuncTunnel:  "1",
		FuncP2P:     "1",
		FuncProxy:   "1",
		FuncNode:    "1",
	}
}

// TestGostDailyLimitValidation 启用全局限速时必须给出合法阈值与速率；保存后缓存即时生效。
func TestGostDailyLimitValidation(t *testing.T) {
	_ = setupConfigDB(t)
	svc := &service{}

	t.Run("启用但阈值为0应拒绝", func(t *testing.T) {
		req := gostReqFixture()
		req.DailyLimitEnable = "1"
		req.DailyLimitGB = 0
		req.DailyLimitMbps = 1
		if err := svc.Gost(req); err == nil {
			t.Fatal("阈值为 0 时应拒绝保存")
		}
	})

	t.Run("启用但速率为0应拒绝", func(t *testing.T) {
		req := gostReqFixture()
		req.DailyLimitEnable = "1"
		req.DailyLimitGB = 50
		req.DailyLimitMbps = 0
		if err := svc.Gost(req); err == nil {
			t.Fatal("速率为 0 时应拒绝保存")
		}
	})

	t.Run("合法配置保存后缓存生效", func(t *testing.T) {
		req := gostReqFixture()
		req.DailyLimitEnable = "1"
		req.DailyLimitGB = 80
		req.DailyLimitMbps = 3
		if err := svc.Gost(req); err != nil {
			t.Fatalf("合法配置应保存成功: %v", err)
		}
		var cfg model.SystemConfigGost
		cache.GetSystemConfigGost(&cfg)
		if cfg.DailyLimitEnable != "1" || cfg.DailyLimitGB != 80 || cfg.DailyLimitMbps != 3 {
			t.Fatalf("缓存配置不符: %+v", cfg)
		}
	})

	t.Run("关闭时保留阈值与速率", func(t *testing.T) {
		req := gostReqFixture()
		req.DailyLimitEnable = "2"
		req.DailyLimitGB = 120
		req.DailyLimitMbps = 4
		if err := svc.Gost(req); err != nil {
			t.Fatalf("关闭策略应保存成功: %v", err)
		}
		var cfg model.SystemConfigGost
		cache.GetSystemConfigGost(&cfg)
		if cfg.DailyLimitEnable != "2" || cfg.DailyLimitGB != 120 || cfg.DailyLimitMbps != 4 {
			t.Fatalf("关闭后数值应保留: %+v", cfg)
		}
	})
}
