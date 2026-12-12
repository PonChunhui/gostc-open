package service

import (
	"errors"

	"go.uber.org/zap"
	"server/repository"
)

type DeleteReq struct {
	Code string `binding:"required" json:"code" label:"编号"`
}

// Delete 删除套餐商品。存量订单按下单快照结算，不受商品删除影响，故无需引用守卫。
func (service *service) Delete(req DeleteReq) error {
	db, _, log := repository.Get("")
	plan, _ := db.SystemPlan.Where(db.SystemPlan.Code.Eq(req.Code)).First()
	if plan == nil {
		return nil
	}
	if _, err := db.SystemPlan.Where(db.SystemPlan.Code.Eq(req.Code)).Delete(); err != nil {
		log.Error("删除套餐商品失败", zap.Error(err))
		return errors.New("操作失败")
	}
	return nil
}
