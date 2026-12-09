package service

import (
	"errors"
	"github.com/shopspring/decimal"
	"go.uber.org/zap"
	"server/model"
	"server/pkg/utils"
	"server/repository"
	"server/repository/cache"
)

type UpdateReq struct {
	Code       string          `binding:"required" json:"code" label:"编号"`
	Account    string          `binding:"required" json:"account" label:"账号"`
	Amount     decimal.Decimal `binding:"required" json:"amount" label:"积分"`
	Password   string          `json:"password" label:"密码"`
	Admin      int             `binding:"required" json:"admin"`
	Remark     string          `json:"remark" label:"备注"`
	GroupCode  string          `json:"groupCode" label:"用户组"`
	GroupExpAt int64           `json:"groupExpAt" label:"用户组到期时间"`
	FallbackGroupCode string   `json:"fallbackGroupCode" label:"到期回落组"`
}

func (service *service) Update(req UpdateReq) error {
	db, _, log := repository.Get("")
	user, _ := db.SystemUser.Where(db.SystemUser.Code.Eq(req.Code)).First()
	if user == nil {
		return errors.New("用户不存在")
	}
	user.Admin = req.Admin
	user.Account = req.Account
	oldAmount := user.Amount
	user.Amount = req.Amount
	user.Remark = req.Remark
	user.GroupCode = req.GroupCode
	// 到期时间以请求字段为准：0=永久（清除回落组）；>0=限时，回落组以请求字段为准（留空到期回落平台默认免费组）
	user.GroupExpAt = req.GroupExpAt
	if user.GroupExpAt <= 0 {
		user.GroupExpAt = 0
		user.PrevGroupCode = ""
	} else {
		if req.FallbackGroupCode != "" {
			fg, _ := db.SystemUserGroup.Where(db.SystemUserGroup.Code.Eq(req.FallbackGroupCode)).First()
			if fg == nil {
				return errors.New("回落用户组不存在")
			}
		}
		user.PrevGroupCode = req.FallbackGroupCode
	}
	if req.Password != "" {
		user.Salt = utils.RandStr(8, utils.AllDict)
		newHash, err := utils.HashPassword(req.Password)
		if err != nil {
			log.Error("生成密码哈希失败", zap.Error(err))
			return errors.New("操作失败")
		}
		user.Password = newHash
	}

	if err := db.SystemUser.Save(user); err != nil {
		log.Error("修改用户失败", zap.Error(err))
		return errors.New("操作失败")
	}
	// 积分变动写账单留痕（差额可正可负），便于对账。
	if !req.Amount.Equal(oldAmount) {
		bill := &model.SystemBill{
			UserCode:     user.Code,
			Kind:         model.BILL_KIND_ADJUST,
			Amount:       req.Amount.Sub(oldAmount),
			BalanceAfter: req.Amount,
			Remark:       "管理员调整积分",
		}
		if err := db.SystemBill.Create(bill); err != nil {
			log.Error("写入积分调整账单失败", zap.String("account", user.Account), zap.Error(err))
		}
	}
	cache.DelUserGroupLimit(user.Code)
	return nil
}
