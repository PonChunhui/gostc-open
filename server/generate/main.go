package main

import (
	"gorm.io/gen"
	"server/model"
)

func main() {
	g := gen.NewGenerator(gen.Config{
		OutPath: "./repository/query",
		Mode:    gen.WithoutContext | gen.WithDefaultQuery | gen.WithQueryInterface, // generate mode
	})

	g.ApplyBasic(
		model.GostAuth{},
		model.GostClient{},
		model.GostClientAdmission{},
		model.GostClientConfig{},
		model.GostClientForward{},
		model.GostClientHost{},
		model.GostClientHostDomain{},
		model.GostClientTunnel{},
		model.GostClientProxy{},
		model.GostClientP2P{},
		model.GostNode{},
		model.GostNodeBind{},
		model.GostNodeRule{},
		model.GostNodeConfig{},
		model.GostLoadBalancerGroup{},
		model.GostNodeDomain{},
		model.GostNodePort{},
		model.GostObs{},
		model.SystemConfig{},
		model.SystemNotice{},
		model.SystemUser{},
		model.SystemUserGroup{},
		model.SystemUserMembership{},
		model.SystemTrafficPack{},
		model.SystemTrafficTier{},
		model.SystemUserQuota{},
		model.SystemUserCheckin{},
		model.SystemUserEmail{},
		model.SystemUserPhone{},
		model.SystemCdkBatch{},
		model.SystemCdk{},
		model.SystemAuditLog{},
		model.GostTunnelHealth{},
		model.SystemAlertRule{},
		model.SystemAlertLog{},
		model.GostMetric{},
		model.SystemCert{},
		model.SystemOrder{},
		model.SystemBill{},
		model.SystemPlan{},
		model.SystemApiToken{},
		model.SystemTunnelTemplate{},
		model.SystemClientVersion{},
		model.SystemReviewConfig{},
		model.SystemReviewHit{},
	)
	g.Execute()
}
