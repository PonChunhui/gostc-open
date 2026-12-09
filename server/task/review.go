package task

import (
	"server/global"
	"server/repository"
	"time"

	"go.uber.org/zap"
)

// reviewHitClean 每天清理超过保留期的审查命中记录（configs.review.retention-days，默认 30）。
func reviewHitClean() {
	db, _, log := repository.Get("")
	before := time.Now().AddDate(0, 0, -global.Config.Review.RetentionDaysOr()).Unix()
	info, err := db.SystemReviewHit.Where(db.SystemReviewHit.LastHitAt.Lt(before)).Delete()
	if err != nil {
		log.Warn("清理审查命中记录失败", zap.Error(err))
		return
	}
	if info.RowsAffected > 0 {
		log.Info("清理审查命中记录", zap.Int64("rows", info.RowsAffected))
	}
}
