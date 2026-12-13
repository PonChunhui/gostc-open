package service

import (
	"errors"
	"time"

	"github.com/shopspring/decimal"
	"server/model"
	"server/pkg/jwt"
	"server/pkg/utils"
	"server/repository"
	"server/service/common/user_group"
)

type UserInfoResp struct {
	Account       string         `json:"account"`
	Amount        string         `json:"amount"`
	CheckinAmount string         `json:"checkinAmount"`
	Admin         int            `json:"admin"`
	Otp           int            `json:"otp"`
	CreatedAt     string         `json:"createdAt"`
	Email         string         `json:"email"`
	Phone         string         `json:"phone"`
	GroupCode     string         `json:"groupCode"`
	GroupName     string         `json:"groupName"`
	GroupExpAt    string         `json:"groupExpAt"`
	Membership    MembershipInfo `json:"membership"`
}

// MembershipInfo 当前生效会员权益摘要（含快照），供创建隧道弹窗/仪表盘展示。
type MembershipInfo struct {
	PlanName     string `json:"planName"`
	ExpAt        string `json:"expAt"` // 空=永久或无会员
	Free         bool   `json:"free"`  // 无会员/管理员=免费不限
	TunnelLimit  int    `json:"tunnelLimit"`
	TunnelUsed   int64  `json:"tunnelUsed"`
	MonthTraffic int    `json:"monthTraffic"`
	MonthUsedGB  string `json:"monthUsedGB"`
	PackGB       int    `json:"packGB"` // 未到期流量包叠加GB
	Limiter      int    `json:"limiter"`
	RLimiter     int    `json:"rLimiter"`
	ConnRate     int    `json:"connRate"`
	CLimiter     int    `json:"cLimiter"`
}

func (service *service) UserInfo(claims jwt.Claims) (result UserInfoResp, err error) {
	db, _, _ := repository.Get("")
	user, _ := db.SystemUser.Preload(db.SystemUser.BindEmail).Where(db.SystemUser.Code.Eq(claims.Code)).First()
	if user == nil {
		return result, errors.New("未查询到账户信息")
	}
	checkIn, _ := db.SystemUserCheckin.Where(
		db.SystemUserCheckin.UserCode.Eq(user.Code),
		db.SystemUserCheckin.EventDate.Eq(time.Now().Format(time.DateOnly)),
	).First()
	if checkIn == nil {
		checkIn = &model.SystemUserCheckin{}
	}

	var groupName, groupExpAt string
	if user.GroupCode != "" {
		group, _ := db.SystemUserGroup.Where(db.SystemUserGroup.Code.Eq(user.GroupCode)).First()
		if group != nil {
			groupName = group.Name
		}
	}
	if user.GroupExpAt > 0 {
		groupExpAt = time.Unix(user.GroupExpAt, 0).Format(time.DateTime)
	}

	var phone string
	if bindPhone, _ := db.SystemUserPhone.Where(db.SystemUserPhone.UserCode.Eq(user.Code)).First(); bindPhone != nil {
		phone = bindPhone.Phone
	}

	// 生效会员权益（快照>覆盖>组基线）；nil=免费不限
	membership := MembershipInfo{Free: true, PlanName: groupName, ExpAt: groupExpAt}
	if limits := user_group.Load(db, user.Code); limits != nil {
		membership.Free = false
		membership.TunnelLimit = limits.TunnelLimit
		membership.TunnelUsed = user_group.TunnelCount(db, user.Code)
		membership.MonthTraffic = limits.MonthTraffic
		membership.Limiter = limits.Limiter
		membership.RLimiter = limits.RLimiter
		membership.ConnRate = limits.ConnRate
		membership.CLimiter = limits.CLimiter
	}
	membership.MonthUsedGB = decimal.NewFromInt(user_group.MonthUsedBytes(user.Code)).DivRound(decimal.NewFromInt(1024*1024*1024), 2).String()
	membership.PackGB = user_group.ActivePackGB(db, user.Code)

	return UserInfoResp{
		Account:       user.Account,
		Amount:        user.Amount.String(),
		Admin:         user.Admin,
		Otp:           utils.TrinaryOperation(user.OtpKey == "", 2, 1),
		CheckinAmount: checkIn.Amount.String(),
		CreatedAt:     user.CreatedAt.Format(time.DateTime),
		Email:         user.BindEmail.Email,
		Phone:         phone,
		GroupCode:     user.GroupCode,
		GroupName:     groupName,
		GroupExpAt:    groupExpAt,
		Membership:    membership,
	}, nil
}
