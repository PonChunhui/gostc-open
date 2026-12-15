package service

import (
	"errors"
	"github.com/shopspring/decimal"
	"server/pkg/utils"
	"server/repository"
	"server/repository/cache"
	"time"
)

type DetailReq struct {
	Code string `binding:"required" json:"code" label:"编号"`
}

// DetailResp 用户详情：基本信息 + 绑定与安全 + 用户组/配额 + 流量/资源统计，供管理端详情页展示。
// 不返回密码、盐、OTP 密钥等敏感字段。
type DetailResp struct {
	Code      string          `json:"code"`
	Account   string          `json:"account"`
	Admin     int             `json:"admin"`
	Status    int             `json:"status"`
	BanReason string          `json:"banReason"`
	Amount    decimal.Decimal `json:"amount"`
	Remark    string          `json:"remark"`
	CreatedAt string          `json:"createdAt"`
	UpdatedAt string          `json:"updatedAt"`

	Email string `json:"email"`
	Phone string `json:"phone"`
	Otp   int    `json:"otp"` // 1=已开启 2=未开启

	// 登录信息：最近一次与上上次成功登录。
	LoginAt     string `json:"loginAt"`
	LoginIP     string `json:"loginIp"`
	LoginUA     string `json:"loginUa"` // 原始 User-Agent，前端解析为“浏览器 · 系统”
	PrevLoginAt string `json:"prevLoginAt"`
	PrevLoginIP string `json:"prevLoginIp"`

	GroupCode     string `json:"groupCode"`
	GroupName     string `json:"groupName"`
	GroupExpAt    string `json:"groupExpAt"` // 空=永久
	PrevGroupCode string `json:"prevGroupCode"`
	PrevGroupName string `json:"prevGroupName"`

	Quota QuotaQueryResp `json:"quota"`

	InputBytes  int64 `json:"inputBytes"`
	OutputBytes int64 `json:"outputBytes"`

	ClientCount  int64 `json:"clientCount"`
	HostCount    int64 `json:"hostCount"`
	ForwardCount int64 `json:"forwardCount"`
	TunnelCount  int64 `json:"tunnelCount"`
	ProxyCount   int64 `json:"proxyCount"`
	P2PCount     int64 `json:"p2pCount"`
}

func (service *service) Detail(req DetailReq) (DetailResp, error) {
	db, _, _ := repository.Get("")
	user, _ := db.SystemUser.Preload(db.SystemUser.BindEmail).Where(db.SystemUser.Code.Eq(req.Code)).First()
	if user == nil {
		return DetailResp{}, errors.New("用户不存在")
	}
	resp := DetailResp{
		Code:          user.Code,
		Account:       user.Account,
		Admin:         user.Admin,
		Status:        user.Status,
		BanReason:     user.BanReason,
		Amount:        user.Amount,
		Remark:        user.Remark,
		CreatedAt:     user.CreatedAt.Format(time.DateTime),
		UpdatedAt:     user.UpdatedAt.Format(time.DateTime),
		Email:         user.BindEmail.Email,
		Otp:           utils.TrinaryOperation(user.OtpKey == "", 2, 1),
		GroupCode:     user.GroupCode,
		PrevGroupCode: user.PrevGroupCode,
	}
	if user.GroupExpAt > 0 {
		resp.GroupExpAt = time.Unix(user.GroupExpAt, 0).Format(time.DateTime)
	}
	phone, _ := db.SystemUserPhone.Where(db.SystemUserPhone.UserCode.Eq(req.Code)).First()
	if phone != nil {
		resp.Phone = phone.Phone
	}
	if user.LoginAt > 0 {
		resp.LoginAt = time.Unix(user.LoginAt, 0).Format(time.DateTime)
	}
	if user.PrevLoginAt > 0 {
		resp.PrevLoginAt = time.Unix(user.PrevLoginAt, 0).Format(time.DateTime)
	}
	resp.LoginIP = user.LoginIP
	resp.LoginUA = user.LoginUA
	resp.PrevLoginIP = user.PrevLoginIP
	if user.GroupCode != "" {
		group, _ := db.SystemUserGroup.Where(db.SystemUserGroup.Code.Eq(user.GroupCode)).First()
		if group != nil {
			resp.GroupName = group.Name
		}
	}
	if user.PrevGroupCode != "" {
		group, _ := db.SystemUserGroup.Where(db.SystemUserGroup.Code.Eq(user.PrevGroupCode)).First()
		if group != nil {
			resp.PrevGroupName = group.Name
		}
	}
	if quota, err := service.QuotaQuery(QuotaQueryReq{Code: req.Code}); err == nil {
		resp.Quota = quota
	}
	obsInfo := cache.GetUserObsDateRange(cache.MONTH_DATEONLY_LIST, user.Code)
	resp.InputBytes = obsInfo.InputBytes
	resp.OutputBytes = obsInfo.OutputBytes
	resp.ClientCount, _ = db.GostClient.Where(db.GostClient.UserCode.Eq(req.Code)).Count()
	resp.HostCount, _ = db.GostClientHost.Where(db.GostClientHost.UserCode.Eq(req.Code)).Count()
	resp.ForwardCount, _ = db.GostClientForward.Where(db.GostClientForward.UserCode.Eq(req.Code)).Count()
	resp.TunnelCount, _ = db.GostClientTunnel.Where(db.GostClientTunnel.UserCode.Eq(req.Code)).Count()
	resp.ProxyCount, _ = db.GostClientProxy.Where(db.GostClientProxy.UserCode.Eq(req.Code)).Count()
	resp.P2PCount, _ = db.GostClientP2P.Where(db.GostClientP2P.UserCode.Eq(req.Code)).Count()
	return resp, nil
}
