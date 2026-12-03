package model

// SystemReviewHit 隧道审查命中记录。TunnelCode 为空表示域名未归属到任何隧道（仅记录，绝不封禁）。
type SystemReviewHit struct {
	Base
	ConfigCode string `gorm:"column:config_code;size:100;index"`
	TunnelCode string `gorm:"column:tunnel_code;size:100;index"` // 空=未归属
	UserCode   string `gorm:"column:user_code;size:100;index"`
	NodeCode   string `gorm:"column:node_code;size:100"`
	Domain     string `gorm:"column:domain;size:200;index"`
	Keyword    string `gorm:"column:keyword;size:100"`
	Snippet    string `gorm:"column:snippet;size:1024"` // ≤512B 脱敏
	Direction  string `gorm:"column:direction;size:10"`
	Method     string `gorm:"column:method;size:10"`
	Path       string `gorm:"column:path;size:500"`
	RemoteAddr string `gorm:"column:remote_addr;size:100"`
	GatewayId  string `gorm:"column:gateway_id;size:100"`
	Action     int    `gorm:"column:action"` // 1记录 2已封禁
	HitCount   int    `gorm:"column:hit_count;default:1"`
	LastHitAt  int64  `gorm:"column:last_hit_at"`
}
