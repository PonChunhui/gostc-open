package model

type FrpClientCfg struct {
	Base
	Name        string     `gorm:"column:name;index;comment:名称"`
	Enable      int        `gorm:"column:enable;size:1;default:1;comment:启用状态"`
	Address     string     `gorm:"column:address;comment:访问地址(仅提示作用)"`
	Platform    string     `gorm:"column:platform;comment:FRP平台(仅提示作用)"`
	Content     string     `gorm:"column:content;comment:配置内容"`
	ContentType string     `gorm:"column:content_type;comment:配置类型"`
	ClientCode  string     `gorm:"column:client_code;index;comment:客户端编号"`
	Client      GostClient `gorm:"foreignKey:ClientCode;references:Code"`
	UserCode    string     `gorm:"column:user_code;index;comment:用户编号"`
	User        SystemUser `gorm:"foreignKey:UserCode;references:Code"`
	// 应用失败归因（配置隧道增强期2）：客户端应用配置失败（多为配置本身错误，永久性）时记录，
	// 不再无限重试/对账重推；apply_error_tag 锁定失败对应的内容版本，用户修改保存后恢复推送。
	ApplyError    string `gorm:"column:apply_error;comment:最近应用失败原因"`
	ApplyErrorAt  int64  `gorm:"column:apply_error_at;comment:最近应用失败时间"`
	ApplyErrorTag string `gorm:"column:apply_error_tag;size:100;comment:失败对应内容版本tag"`
}
