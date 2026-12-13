package service

import (
	"errors"

	"go.uber.org/zap"
	"server/model"
	"server/pkg/jwt"
	"server/repository"
	"server/repository/cache"
	"server/repository/query"
	"server/service/common/bill"
	"server/service/common/user_group"
)

type BuyPlanPointsReq struct {
	Code string `binding:"required" json:"code"` // 档位编号
}

// BuyPlanPoints 积分购买会员档位（1:1 折算）：扣积分+consume 账单+统一授予（快照+隧道联动）。
func (s *service) BuyPlanPoints(claims jwt.Claims, req BuyPlanPointsReq) error {
	db, _, log := repository.Get("")
	tier, _ := db.SystemPlan.Where(
		db.SystemPlan.Code.Eq(req.Code),
		db.SystemPlan.Status.Eq(model.PLAN_STATUS_ON),
	).First()
	if tier == nil {
		return errors.New("档位不存在或已下架")
	}
	price := tier.Price
	if !price.IsPositive() {
		return errors.New("档位定价无效")
	}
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
			log.Error("积分购买扣减失败", zap.Error(err))
			return errors.New("操作失败")
		}
		if info.RowsAffected == 0 {
			return errors.New("积分扣减冲突，请重试")
		}
		// 同步内存值：GrantMembership 内 Save(user) 会全量写回，避免覆盖条件更新结果
		user.Amount = user.Amount.Sub(price)
		user.Version++
		if err := bill.Write(tx, model.BILL_KIND_CONSUME, user.Code, "", price.Neg(), user.Amount, "积分购买会员档位 "+tier.Name); err != nil {
			return errors.New("记账失败")
		}
		return user_group.GrantMembership(tx, user, tier.GroupCode, tier.DurationDays, tier.Code, "", model.MEMBERSHIP_SOURCE_POINTS)
	})
	if err != nil {
		return err
	}
	cache.DelUserGroupLimit(claims.Code)
	return nil
}
