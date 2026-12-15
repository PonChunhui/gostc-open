package service

import (
	"github.com/shopspring/decimal"
	"gorm.io/gen"
	"server/pkg/bean"
	"server/repository"
	"server/repository/cache"
	"time"
)

type PageReq struct {
	bean.PageParam
	Account string `json:"account"`
	Admin   int    `json:"admin"`
	Email   string `json:"email"`
	Status  int    `json:"status"`
}

type Item struct {
	Code          string          `json:"code"`
	Account       string          `json:"account"`
	Admin         int             `json:"admin"`
	Amount        decimal.Decimal `json:"amount"`
	Remark        string          `json:"remark"`
	Email         string          `json:"email"`
	Phone         string          `json:"phone"`
	CreatedAt     string          `json:"createdAt"`
	InputBytes    int64           `json:"inputBytes"`
	OutputBytes   int64           `json:"outputBytes"`
	GroupCode     string          `json:"groupCode"`
	GroupName     string          `json:"groupName"`
	GroupExpAt    string          `json:"groupExpAt"`
	PrevGroupCode string          `json:"prevGroupCode"`
	PrevGroupName string          `json:"prevGroupName"`
	HasQuota      bool            `json:"hasQuota"`
	Status        int             `json:"status"`
	BanReason     string          `json:"banReason"`
}

func (service *service) Page(req PageReq) (list []Item, total int64) {
	db, _, _ := repository.Get("")
	var where []gen.Condition
	if req.Account != "" {
		where = append(where, db.SystemUser.Account.Like("%"+req.Account+"%"))
	}
	if req.Admin > 0 {
		where = append(where, db.SystemUser.Admin.Eq(req.Admin))
	}
	if req.Status > 0 {
		where = append(where, db.SystemUser.Status.Eq(req.Status))
	}
	users, total, _ := db.SystemUser.Preload(db.SystemUser.BindEmail).Where(where...).Order(db.SystemUser.Id.Desc()).FindByPage(req.GetOffset(), req.GetLimit())
	groups, _ := db.SystemUserGroup.Find()
	var groupNames = make(map[string]string)
	for _, group := range groups {
		groupNames[group.Code] = group.Name
	}
	// 批量查当页用户的配额覆盖行，标记 HasQuota。
	var userCodes []string
	for _, user := range users {
		userCodes = append(userCodes, user.Code)
	}
	var quotaSet = make(map[string]bool)
	if len(userCodes) > 0 {
		quotas, _ := db.SystemUserQuota.Where(db.SystemUserQuota.UserCode.In(userCodes...)).Find()
		for _, q := range quotas {
			quotaSet[q.UserCode] = true
		}
	}
	// 批量查当页用户绑定的手机号，供列表"手机号"列展示。
	var phoneMap = make(map[string]string)
	if len(userCodes) > 0 {
		phones, _ := db.SystemUserPhone.Where(db.SystemUserPhone.UserCode.In(userCodes...)).Find()
		for _, p := range phones {
			phoneMap[p.UserCode] = p.Phone
		}
	}
	for _, user := range users {
		obsInfo := cache.GetUserObsDateRange(cache.MONTH_DATEONLY_LIST, user.Code)
		var groupExpAt string
		if user.GroupExpAt > 0 {
			groupExpAt = time.Unix(user.GroupExpAt, 0).Format(time.DateTime)
		}
		list = append(list, Item{
			Code:          user.Code,
			Account:       user.Account,
			Admin:         user.Admin,
			Amount:        user.Amount,
			Remark:        user.Remark,
			Email:         user.BindEmail.Email,
			Phone:         phoneMap[user.Code],
			CreatedAt:     user.CreatedAt.Format(time.DateTime),
			InputBytes:    obsInfo.InputBytes,
			OutputBytes:   obsInfo.OutputBytes,
			GroupCode:     user.GroupCode,
			GroupName:     groupNames[user.GroupCode],
			GroupExpAt:    groupExpAt,
			PrevGroupCode: user.PrevGroupCode,
			PrevGroupName: groupNames[user.PrevGroupCode],
			HasQuota:      quotaSet[user.Code],
			Status:        user.Status,
			BanReason:     user.BanReason,
		})
	}
	return list, total
}
