package service

import (
	"errors"

	"github.com/shopspring/decimal"
	"go.uber.org/zap"
	"server/model"
	"server/repository"
)

type CreateReq struct {
	IndexValue   int    `json:"indexValue" label:"排序"`
	Name         string `binding:"required" json:"name" label:"商品名称"`
	GroupCode    string `binding:"required" json:"groupCode" label:"目标用户组"`
	Price        string `binding:"required" json:"price" label:"售价(元)"`
	DurationDays int    `json:"durationDays" label:"有效天数"`
	Status       int    `json:"status" label:"状态"`
	Remark       string `json:"remark" label:"备注"`
}

func (service *service) Create(req CreateReq) error {
	price, err := decimal.NewFromString(req.Price)
	if err != nil || !price.IsPositive() {
		return errors.New("售价无效")
	}
	if price.Exponent() < -2 {
		return errors.New("售价最多两位小数")
	}
	if price.GreaterThan(decimal.NewFromInt(100000)) {
		return errors.New("售价超出单笔限额(100000元)")
	}
	if req.DurationDays < 0 {
		return errors.New("有效天数无效")
	}
	db, _, log := repository.Get("")
	if group, _ := db.SystemUserGroup.Where(db.SystemUserGroup.Code.Eq(req.GroupCode)).First(); group == nil {
		return errors.New("目标用户组不存在")
	}
	if other, _ := db.SystemPlan.Where(db.SystemPlan.Name.Eq(req.Name)).First(); other != nil {
		return errors.New("该商品名称已被使用")
	}
	status := req.Status
	if status != model.PLAN_STATUS_OFF {
		status = model.PLAN_STATUS_ON
	}
	plan := &model.SystemPlan{
		IndexValue:   req.IndexValue,
		Name:         req.Name,
		GroupCode:    req.GroupCode,
		Price:        price,
		DurationDays: req.DurationDays,
		Status:       status,
		Remark:       req.Remark,
	}
	if err := db.SystemPlan.Create(plan); err != nil {
		log.Error("新增套餐商品失败", zap.Error(err))
		return errors.New("操作失败")
	}
	// IndexValue 带 default:1000，GORM Create 省略零值；用 req 值显式落库。
	if _, err := db.SystemPlan.Where(db.SystemPlan.Code.Eq(plan.Code)).UpdateSimple(
		db.SystemPlan.IndexValue.Value(req.IndexValue),
	); err != nil {
		return errors.New("操作失败")
	}
	return nil
}
