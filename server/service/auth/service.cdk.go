package service

import (
	"errors"
	"strings"
	"time"

	"go.uber.org/zap"
	"server/global"
	"server/model"
	"server/pkg/jwt"
	"server/repository"
	"server/repository/cache"
	"server/repository/query"
	"server/service/common/user_group"
)

type CdkRedeemReq struct {
	Secret string `binding:"required" json:"secret" label:"卡密"`
}

type CdkRedeemResp struct {
	Amount     string `json:"amount"`
	GroupName  string `json:"groupName"`
	GroupDays  int    `json:"groupDays"`
	GroupExpAt string `json:"groupExpAt"`
	PackGB     int    `json:"packGB"`
}

// applyGroupGrant 将批次发放的用户组应用到用户，语义见 user_group.ApplyGrant（CDK 与套餐结算共用）。
func applyGroupGrant(user *model.SystemUser, groupCode string, days int, now time.Time) {
	user_group.ApplyGrant(user, groupCode, days, now)
}

func (service *service) CdkRedeem(claims jwt.Claims, req CdkRedeemReq) (result CdkRedeemResp, err error) {
	secret := strings.ToUpper(strings.TrimSpace(req.Secret))
	if secret == "" {
		return result, errors.New("请输入卡密")
	}

	db, _, log := repository.Get("")
	var groupName string
	err = db.Transaction(func(tx *query.Query) error {
		card, _ := tx.SystemCdk.Where(tx.SystemCdk.Secret.Eq(secret)).First()
		if card == nil {
			return errors.New("卡密不存在")
		}
		if card.Status != model.CDK_STATUS_UNUSED {
			return errors.New("卡密已被使用或已停用")
		}
		batch, _ := tx.SystemCdkBatch.Where(tx.SystemCdkBatch.Code.Eq(card.BatchCode)).First()
		if batch == nil {
			return errors.New("卡密批次异常")
		}
		user, err := tx.SystemUser.Where(tx.SystemUser.Code.Eq(claims.Code)).First()
		if err != nil {
			return errors.New("账号错误")
		}

		now := time.Now()
		if batch.Amount.IsPositive() {
			user.Amount = user.Amount.Add(batch.Amount)
		}

		// 条件更新兜底并发：仅未使用状态可被置为已兑换
		info, err := tx.SystemCdk.Where(
			tx.SystemCdk.Code.Eq(card.Code),
			tx.SystemCdk.Status.Eq(model.CDK_STATUS_UNUSED),
		).UpdateSimple(
			tx.SystemCdk.Status.Value(model.CDK_STATUS_USED),
			tx.SystemCdk.UserCode.Value(user.Code),
			tx.SystemCdk.Account.Value(user.Account),
			tx.SystemCdk.UsedAt.Value(now.Unix()),
		)
		if err != nil {
			log.Error("兑换卡密失败", zap.Error(err))
			return errors.New("兑换失败")
		}
		if info.RowsAffected == 0 {
			return errors.New("卡密已被使用或已停用")
		}
		if batch.GroupCode != "" {
			// 统一授予入口：组语义 + 权益快照 + 订阅隧道到期对齐（含积分变动一并保存）
			if err := user_group.GrantMembership(tx, user, batch.GroupCode, batch.GroupDays, "", "", model.MEMBERSHIP_SOURCE_CDK); err != nil {
				return err
			}
		} else if err := tx.SystemUser.Save(user); err != nil {
			log.Error("兑换卡密失败", zap.Error(err))
			return errors.New("兑换失败")
		}
		if batch.PackGB > 0 {
			// 流量包卡密：按批次 GB 发包，有效期取站点配置
			validDays := global.Config.Traffic.ValidDaysOr()
			if err := tx.SystemTrafficPack.Create(&model.SystemTrafficPack{
				UserCode: user.Code,
				PackID:   "cdk",
				GB:       batch.PackGB,
				ExpAt:    time.Now().Add(time.Duration(validDays) * 24 * time.Hour).Unix(),
				Source:   model.TRAFFIC_PACK_SOURCE_CDK,
			}); err != nil {
				log.Error("卡密发放流量包失败", zap.Error(err))
				return errors.New("兑换失败")
			}
		}
		result.PackGB = batch.PackGB

		result.Amount = batch.Amount.String()
		result.GroupDays = batch.GroupDays
		if user.GroupExpAt > 0 {
			result.GroupExpAt = time.Unix(user.GroupExpAt, 0).Format(time.DateTime)
		}
		if batch.GroupCode != "" {
			group, _ := tx.SystemUserGroup.Where(tx.SystemUserGroup.Code.Eq(batch.GroupCode)).First()
			if group != nil {
				groupName = group.Name
			}
		}
		return nil
	})
	if err != nil {
		return result, err
	}
	result.GroupName = groupName
	cache.DelUserGroupLimit(claims.Code)
	return result, nil
}
