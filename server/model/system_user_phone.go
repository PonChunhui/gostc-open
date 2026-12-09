package model

type SystemUserPhone struct {
	Base
	Phone    string `gorm:"column:phone;size:20;uniqueIndex;comment:手机号"`
	UserCode string `gorm:"column:user_code;size:100;uniqueIndex;comment:用户编号"`
}
