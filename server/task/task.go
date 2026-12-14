package task

import (
	"fmt"
	"server/bootstrap"
	"server/global"
)

func init() {
	// 注入即时健康探测触发器，供节点重连/面板重启后重建隧道注册态。
	global.HealthProbeTrigger = ScheduleHealthProbe

	bootstrap.TaskFunc = func() {
		_, _ = global.Cron.AddFunc("0 0 * * *", gostObs)
		_, _ = global.Cron.AddFunc("0 0 * * *", tunnelClean) // 每天，清理旧隧道
		_, _ = global.Cron.AddFunc("0 * * * *", cdkExpire)   // 每小时，限时用户组到期回落
		_, _ = global.Cron.AddFunc("@every 1m", orderExpire) // 每分钟，关闭过期未支付订单

		healthSec := global.Config.Health.IntervalSec
		if healthSec <= 0 {
			healthSec = 30
		}
		_, _ = global.Cron.AddFunc(fmt.Sprintf("@every %ds", healthSec), healthProbe) // 隧道健康探测
		_, _ = global.Cron.AddFunc("@every 5m", cleanupOrphanHealthTask)              // 兜底清理孤儿健康记录（隧道已删但健康行残留，名称显示「-」）

		// 推送对账，周期重推离线期间丢失的配置推送。
		_, _ = global.Cron.AddFunc(fmt.Sprintf("@every %ds", global.Config.Reconcile.PushReconcileSecOr()), reconcilePushes)
		// C2/C6：期望态对账兜底，比对客户端应用态上报，补推缺失/清理多余隧道。
		_, _ = global.Cron.AddFunc(fmt.Sprintf("@every %ds", global.Config.Reconcile.PushReconcileSecOr()), reconcileExpectedState)

		metricSec := global.Config.Metric.AggregateSec
		if metricSec <= 0 {
			metricSec = 60
		}
		_, _ = global.Cron.AddFunc(fmt.Sprintf("@every %ds", metricSec), metricCollect)     // 指标采集
		_, _ = global.Cron.AddFunc(fmt.Sprintf("@every %ds", metricSec), nodeMetricsScrape) // D：节点 frps 监控端点抓取
		_, _ = global.Cron.AddFunc("@every 1h", metricClean)                                // 每小时，清理历史指标
		_, _ = global.Cron.AddFunc("30 3 * * *", auditClean)                                // 每天，清理过期审计日志
		_, _ = global.Cron.AddFunc("0 4 * * *", certExpireScan)                             // 每天，证书到期扫描
		_, _ = global.Cron.AddFunc("0 5 * * *", certRenew)                                  // 每天，ACME 证书自动续期
		_, _ = global.Cron.AddFunc("@every 5m", p2pRelayFlush)                              // P2P 中继流量落库
		_, _ = global.Cron.AddFunc("0 6 * * *", reviewHitClean)                             // 每天，清理过期审查命中记录
		_, _ = global.Cron.AddFunc("@every 5m", diskGuard)                                  // 磁盘水位守护（防写满截断）

		// 启动即清理一次历史孤儿健康记录（与探测开关无关），随后由 5m 周期兜底。
		cleanupOrphanHealthTask()

		// 启动即执行一次数据保留清理：每日固定时刻的 cron 在停机/重启窗口容易被错过，
		// 放 goroutine 执行避免阻塞服务启动；与小时/每日任务通过各自 mutex 防重入。
		go metricClean()
		go auditClean()
	}
}
