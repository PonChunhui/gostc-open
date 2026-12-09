package task

import (
	"os"
	"path/filepath"
	"server/global"

	"go.uber.org/zap"
)

// diskGuard 磁盘水位守护：防止磁盘写满导致 nginx 缓冲截断/面板异常（2026-12-06 事故）。
// 每 5 分钟检查数据目录所在分区使用率；超阈值告警并清理可安全回收的调试日志。
func diskGuard() {
	dir := global.BASE_PATH
	usage := diskUsagePercent(dir)
	if usage >= 90 {
		global.Logger.Warn("磁盘水位过高，请及时清理（数据目录所在分区）", zap.Int("usagePercent", usage))
	}
	// 调试 SQL 日志超 200MB 截断（可安全回收，不影响业务数据）。
	sqlLog := filepath.Join(dir, "data", "sql.log")
	if st, err := os.Stat(sqlLog); err == nil && st.Size() > 200<<20 {
		size := st.Size()
		_ = os.Truncate(sqlLog, 0)
		global.Logger.Warn("sql.log 超 200MB 已截断", zap.Int64("size", size))
	}
	// 运行日志超 500MB 截断。
	runLog := filepath.Join(dir, "data", "gostc.log")
	if st, err := os.Stat(runLog); err == nil && st.Size() > 500<<20 {
		_ = os.Truncate(runLog, 0)
	}
}