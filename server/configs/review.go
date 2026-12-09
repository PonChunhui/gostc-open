package configs

// Review 隧道内容审查（P8）面板侧配置。
type Review struct {
	RetentionDays int `yaml:"retention-days"` // 命中记录保留天数，默认 30
	HitDedupSec   int `yaml:"hit-dedup-sec"`  // 同隧道+关键词处置去重窗口（秒），默认 60
}

// RetentionDaysOr 返回命中记录保留天数（默认 30）。
func (r Review) RetentionDaysOr() int {
	if r.RetentionDays <= 0 {
		return 30
	}
	return r.RetentionDays
}

// HitDedupSecOr 返回处置去重窗口秒数（默认 60）。
func (r Review) HitDedupSecOr() int {
	if r.HitDedupSec <= 0 {
		return 60
	}
	return r.HitDedupSec
}
