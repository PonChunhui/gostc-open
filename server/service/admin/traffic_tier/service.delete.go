package service

import (
	"errors"

	"go.uber.org/zap"
	"server/repository"
)

type DeleteReq struct {
	Code string `binding:"required" json:"code" label:"编号"`
}

// Delete 删除档位。已购流量包按购买时快照，不受删除影响。
func (service *service) Delete(req DeleteReq) error {
	db, _, log := repository.Get("")
	tier, _ := db.SystemTrafficTier.Where(db.SystemTrafficTier.Code.Eq(req.Code)).First()
	if tier == nil {
		return nil
	}
	if _, err := db.SystemTrafficTier.Where(db.SystemTrafficTier.Code.Eq(req.Code)).Delete(); err != nil {
		log.Error("删除流量包档位失败", zap.Error(err))
		return errors.New("操作失败")
	}
	return nil
}
