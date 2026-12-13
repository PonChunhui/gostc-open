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
	"server/service/common/tunnel_quota"
	"time"
)

type RenewReq struct {
	Code string `binding:"required" json:"code"`
}

func (service *service) Renew(claims jwt.Claims, req RenewReq) error {
	db, _, log := repository.Get("")
	return db.Transaction(func(tx *query.Query) error {
		user, _ := tx.SystemUser.Where(tx.SystemUser.Code.Eq(claims.Code)).First()
		if user == nil {
			return errors.New("用户错误")
		}

		host, _ := tx.GostClientHost.Where(
			tx.GostClientHost.UserCode.Eq(user.Code),
			tx.GostClientHost.Code.Eq(req.Code),
		).First()
		if host == nil {
			return errors.New("操作失败")
		}
		if host.Status == model.STATUS_BANNED {
			return errors.New("该隧道已被封禁，无法续费")
		}

		// 订阅隧道（零价/零周期）随会员到期，不支持单独续费
		if host.Amount.IsZero() && host.Cycle == 0 && host.ChargingType == model.GOST_CONFIG_CHARGING_CUCLE_DAY {
			return errors.New("订阅隧道随会员到期，请续费会员套餐")
		}
		var expAt = time.Unix(host.ExpAt, 0)
		if expAt.Unix() < time.Now().Unix() {
			expAt = time.Now()
		}
		switch host.ChargingType {
		case model.GOST_CONFIG_CHARGING_CUCLE_DAY:
			expAt = expAt.Add(time.Duration(host.Cycle) * 24 * time.Hour)
			if user.Amount.LessThan(host.Amount) {
				return errors.New("积分不足")
			}

			info, err := tx.SystemUser.Where(
				tx.SystemUser.Code.Eq(user.Code),
				tx.SystemUser.Version.Eq(user.Version),
			).UpdateSimple(
				tx.SystemUser.Amount.Value(user.Amount.Sub(host.Amount)),
				tx.SystemUser.Version.Value(user.Version+1),
			)
			if err != nil {
				log.Error("扣减积分失败", zap.Error(err))
				return errors.New("操作失败")
			}
			if info.RowsAffected == 0 {
				return errors.New("积分扣减冲突，请重试")
			}
			if err := bill.Write(tx, model.BILL_KIND_CONSUME, user.Code, "", host.Amount.Neg(), user.Amount.Sub(host.Amount), "续费域名解析 "+host.Name); err != nil {
				log.Error("写入消费账单失败", zap.Error(err))
				return errors.New("操作失败")
			}
		case model.GOST_CONFIG_CHARGING_ONLY_ONCE, model.GOST_CONFIG_CHARGING_FREE:
			return nil
		}
		host.Status = 1
		host.ExpAt = expAt.Unix()
		if err := tx.GostClientHost.Save(host); err != nil {
			log.Error("续费用户端口转发失败", zap.Error(err))
			return errors.New("操作失败")
		}
		cache.SetTunnelInfo(cache.TunnelInfo{
			Code:        host.Code,
			Type:        model.GOST_TUNNEL_TYPE_HOST,
			ClientCode:  host.ClientCode,
			UserCode:    host.UserCode,
			NodeCode:    host.NodeCode,
			ChargingTye: host.ChargingType,
			ExpAt:       host.ExpAt,
			Limiter:     host.Limiter,
			LimitTotal:  host.LimitTotal,
		})
		tunnel_quota.Refresh(tx, host.Code, host.ChargingType, host.Cycle, host.ExpAt, host.CreatedAt)
		return nil
	})
}
