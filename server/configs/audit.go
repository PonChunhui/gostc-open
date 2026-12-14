package configs

// Audit 审计日志保留配置。
type Audit struct {
	RetentionDays int `yaml:"retention-days"` // 审计日志保留天数，默认 180
}

// RetentionDaysOr 返回审计日志保留天数（默认 180）。
func (a Audit) RetentionDaysOr() int {
	if a.RetentionDays <= 0 {
		return 180
	}
	return a.RetentionDays
}
