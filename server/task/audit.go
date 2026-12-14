package task

import (
	"sync"
	"time"

	"server/global"
	"server/repository"

	"go.uber.org/zap"
)

// auditClean 清理超过保留期的审计日志（configs.audit.retention-days，默认 180 天）。
// 调度：启动时执行一次 + 每日 03:30；同样按批删除，避免大事务长时间占用 SQLite 单连接。
var auditCleanMu sync.Mutex

func auditClean() {
	days := global.Config.Audit.RetentionDaysOr()
	db, _, log := repository.Get("")
	if !auditCleanMu.TryLock() {
		log.Info("清理审计日志跳过：上一轮尚未结束")
		return
	}
	defer auditCleanMu.Unlock()

	const batchSize = 5000
	started := time.Now()
	cutoff := started.AddDate(0, 0, -days)
	deleted := int64(0)
	for {
		var ids []int
		if err := db.SystemAuditLog.Where(db.SystemAuditLog.CreatedAt.Lt(cutoff)).Limit(batchSize).Pluck(db.SystemAuditLog.Id, &ids); err != nil {
			log.Warn("清理审计日志失败", zap.Int64("deleted", deleted), zap.Error(err))
			return
		}
		if len(ids) == 0 {
			break
		}
		info, err := db.SystemAuditLog.Where(db.SystemAuditLog.Id.In(ids...)).Delete()
		if err != nil {
			log.Warn("清理审计日志失败", zap.Int64("deleted", deleted), zap.Error(err))
			return
		}
		deleted += info.RowsAffected
	}
	log.Info("清理审计日志完成",
		zap.Int("retention_days", days),
		zap.Int64("deleted", deleted),
		zap.String("cutoff", cutoff.Format(time.DateTime)),
		zap.Duration("cost", time.Since(started)),
	)
}
