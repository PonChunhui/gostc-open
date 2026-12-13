package service

import (
	"errors"
	"strconv"
	"time"

	"go.uber.org/zap"
	"server/model"
	"server/pkg/jwt"
	"server/repository"
	"server/repository/cache"
	"server/repository/query"
	"server/service/common/bill"
	catalog "server/service/common/traffic"
)

type BuyReq struct {
	ID string `binding:"required" json:"id"` // 档位ID
}

// BuyPoints 积分购买流量包（1:1 折算）：扣积分+consume 账单+发包（快照 GB，到期作废）。
func (s *service) BuyPoints(claims jwt.Claims, req BuyReq) error {
	db, _, log := repository.Get("")
	pack := catalog.Resolve(db, req.ID)
	if pack == nil {
		return errors.New("流量包档位不存在或已下架")
	}
	price := pack.Price
	if !price.IsPositive() {
		return errors.New("流量包定价无效")
	}
	validDays := catalog.ValidDays()
	err := db.Transaction(func(tx *query.Query) error {
		user, _ := tx.SystemUser.Where(tx.SystemUser.Code.Eq(claims.Code)).First()
		if user == nil {
			return errors.New("用户错误")
		}
		if user.Amount.LessThan(price) {
			return errors.New("积分不足")
		}
		info, err := tx.SystemUser.Where(
			tx.SystemUser.Code.Eq(user.Code),
			tx.SystemUser.Version.Eq(user.Version),
		).UpdateSimple(
			tx.SystemUser.Amount.Value(user.Amount.Sub(price)),
			tx.SystemUser.Version.Value(user.Version+1),
		)
		if err != nil {
			log.Error("积分购买流量包扣减失败", zap.Error(err))
			return errors.New("操作失败")
		}
		if info.RowsAffected == 0 {
			return errors.New("积分扣减冲突，请重试")
		}
		if err := bill.Write(tx, model.BILL_KIND_CONSUME, user.Code, "", price.Neg(), user.Amount.Sub(price), "积分购买流量包 "+strconv.Itoa(pack.GB)+"GB"); err != nil {
			return errors.New("记账失败")
		}
		return tx.SystemTrafficPack.Create(&model.SystemTrafficPack{
			UserCode: user.Code,
			PackID:   pack.ID,
			GB:       pack.GB,
			ExpAt:    time.Now().Add(time.Duration(validDays) * 24 * time.Hour).Unix(),
			Source:   model.TRAFFIC_PACK_SOURCE_POINTS,
		})
	})
	if err != nil {
		return err
	}
	cache.DelUserGroupLimit(claims.Code)
	return nil
}
