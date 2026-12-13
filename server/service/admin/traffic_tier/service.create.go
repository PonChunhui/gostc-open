package service

import (
	"errors"

	"github.com/shopspring/decimal"
	"go.uber.org/zap"
	"server/model"
	"server/repository"
)

type CreateReq struct {
	IndexValue int    `json:"indexValue" label:"排序"`
	GB         int    `binding:"required" json:"gb" label:"流量GB"`
	Price      string `binding:"required" json:"price" label:"售价(元)"`
	Status     int    `json:"status" label:"状态"`
	Remark     string `json:"remark" label:"备注"`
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
	if req.GB <= 0 {
		return errors.New("流量GB需大于0")
	}
	status := req.Status
	if status != model.TRAFFIC_TIER_STATUS_OFF {
		status = model.TRAFFIC_TIER_STATUS_ON
	}
	db, _, log := repository.Get("")
	tier := &model.SystemTrafficTier{
		IndexValue: req.IndexValue,
		GB:         req.GB,
		Price:      price,
		Status:     status,
		Remark:     req.Remark,
	}
	if err := db.SystemTrafficTier.Create(tier); err != nil {
		log.Error("新增流量包档位失败", zap.Error(err))
		return errors.New("操作失败")
	}
	if _, err := db.SystemTrafficTier.Where(db.SystemTrafficTier.Code.Eq(tier.Code)).UpdateSimple(
		db.SystemTrafficTier.IndexValue.Value(req.IndexValue),
	); err != nil {
		return errors.New("操作失败")
	}
	return nil
}
