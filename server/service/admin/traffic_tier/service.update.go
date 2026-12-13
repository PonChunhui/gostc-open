package service

import (
	"errors"

	"github.com/shopspring/decimal"
	"go.uber.org/zap"
	"server/model"
	"server/repository"
)

type UpdateReq struct {
	Code       string `binding:"required" json:"code" label:"编号"`
	IndexValue int    `json:"indexValue" label:"排序"`
	GB         int    `binding:"required" json:"gb" label:"流量GB"`
	Price      string `binding:"required" json:"price" label:"售价(元)"`
	Status     int    `json:"status" label:"状态"`
	Remark     string `json:"remark" label:"备注"`
}

func (service *service) Update(req UpdateReq) error {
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
	tier, _ := db.SystemTrafficTier.Where(db.SystemTrafficTier.Code.Eq(req.Code)).First()
	if tier == nil {
		return errors.New("档位不存在")
	}
	// 已购流量包按购买时 GB/价格快照，改档不影响存量。
	if _, err := db.SystemTrafficTier.Where(db.SystemTrafficTier.Code.Eq(req.Code)).UpdateSimple(
		db.SystemTrafficTier.IndexValue.Value(req.IndexValue),
		db.SystemTrafficTier.GB.Value(req.GB),
		db.SystemTrafficTier.Price.Value(price),
		db.SystemTrafficTier.Status.Value(status),
		db.SystemTrafficTier.Remark.Value(req.Remark),
	); err != nil {
		log.Error("修改流量包档位失败", zap.Error(err))
		return errors.New("操作失败")
	}
	return nil
}
