package model

type GostNodeRule struct {
	Base
	Name     string `gorm:"column:name;size:100;comment:规则名称"`
	Kind     string `gorm:"column:kind;size:50;comment:规则类型"`
	UserCode string `gorm:"column:user_code;size:100;comment:独享用户编号"`
}