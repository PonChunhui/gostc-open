package service

import (
	"gorm.io/gen"
	"server/global"
	"server/pkg/bean"
	"server/pkg/crypto"
	"server/pkg/jwt"
	"server/pkg/utils"
	"server/repository"
	cache2 "server/repository/cache"
	"server/repository/query"
	"server/service/common/warn_msg"
	"time"
)

type PageReq struct {
	bean.PageParam
	Name       string `json:"name"`
	Enable     int    `json:"enable"`
	ClientCode string `json:"clientCode"`
}

type Item struct {
	Code                  string     `json:"code"`
	Name                  string     `json:"name"`
	TargetIp              string     `json:"targetIp"`
	TargetPort            string     `json:"targetPort"`
	TargetHttps           int        `json:"targetHttps"`
	DomainPrefix          string     `json:"domainPrefix"`
	DomainFull            string     `json:"domainFull"`
	CustomDomain          string     `json:"customDomain"`
	CustomCert            string     `json:"customCert"`
	CustomKey             string     `json:"customKey"`
	CustomEnable          int        `json:"customEnable"`
	CustomForceHttps      int        `json:"customForceHttps"`
	CustomDomainMatcher   int        `json:"customDomainMatcher"`
	CertCode              string     `json:"certCode"`
	Node                  ItemNode   `json:"node"`
	Client                ItemClient `json:"client"`
	Config                ItemConfig `json:"config"`
	Enable                int        `json:"enable"`
	Status                int        `json:"status"`
	WarnMsg               string     `json:"warnMsg"`
	CreatedAt             string     `json:"createdAt"`
	InputBytes            int64      `json:"inputBytes"`
	OutputBytes           int64      `json:"outputBytes"`
	WhiteEnable           int        `json:"whiteEnable"`
	WhiteList             []string   `json:"whiteList"`
	BlackEnable           int        `json:"blackEnable"`
	BlackList             []string   `json:"blackList"`
	UseEncryption         int        `json:"useEncryption"`
	UseCompression        int        `json:"useCompression"`
	PoolCount             int        `json:"poolCount"`
	Locations             []string   `json:"locations"`
	HostHeaderRewrite     string     `json:"hostHeaderRewrite"`
	LoadBalancerGroup     string     `json:"loadBalancerGroup"`
	LoadBalancerGroupCode string     `json:"loadBalancerGroupCode"`
	LoadBalancerGroupName string     `json:"loadBalancerGroupName"`
	HealthCheckType       string     `json:"healthCheckType"`
	HealthCheckPath       string     `json:"healthCheckPath"`
	HealthCheckInterval   int        `json:"healthCheckInterval"`
	HealthCheckTimeout    int        `json:"healthCheckTimeout"`
	HealthCheckMaxFailed  int        `json:"healthCheckMaxFailed"`
}

type ItemClient struct {
	Name   string `json:"name"`
	Code   string `json:"code"`
	Online int    `json:"online"`
}

type ItemNode struct {
	Code               string `json:"code"`
	Name               string `json:"name"`
	Address            string `json:"address"`
	Online             int    `json:"online"`
	Domain             string `json:"domain"`
	CustomDomain       int    `json:"customDomain"`
	AllowDomainMatcher int    `json:"allowDomainMatcher"`
	MaxPoolCount       int    `json:"maxPoolCount"`
}

type ItemConfig struct {
	ChargingType int    `json:"chargingType"`
	Cycle        int    `json:"cycle"`
	Amount       string `json:"amount"`
	Limiter      int    `json:"limiter"`
	RLimiter     int    `json:"rLimiter"`
	ConnRate     int    `json:"connRate"`
	CLimiter     int    `json:"cLimiter"`
	LimitTotal   int    `json:"limitTotal"`
	ExpAt        string `json:"expAt"`
}

func (service *service) Page(claims jwt.Claims, req PageReq) (list []Item, total int64) {
	db, _, _ := repository.Get("")
	var where = []gen.Condition{
		db.GostClientHost.UserCode.Eq(claims.Code),
	}
	if req.Name != "" {
		where = append(where, db.GostClientHost.Name.Like("%"+req.Name+"%"))
	}
	if req.Enable > 0 {
		where = append(where, db.GostClientHost.Enable.Eq(req.Enable))
	}
	if req.ClientCode != "" {
		where = append(where, db.GostClientHost.ClientCode.Eq(req.ClientCode))
	}
	hosts, total, _ := db.GostClientHost.Preload(
		db.GostClientHost.User,
		db.GostClientHost.Client,
		db.GostClientHost.Node,
	).Where(where...).Order(db.GostClientHost.Id.Desc()).FindByPage(req.GetOffset(), req.GetLimit())
	for _, host := range hosts {
		obsInfo := cache2.GetTunnelObsDateRange(cache2.MONTH_DATEONLY_LIST, host.Code)
		list = append(list, Item{
			Code:                host.Code,
			Name:                host.Name,
			TargetIp:            host.TargetIp,
			TargetPort:          host.TargetPort,
			TargetHttps:         host.TargetHttps,
			DomainPrefix:        host.DomainPrefix,
			DomainFull:          host.Node.GetDomainFull(host.DomainPrefix, host.GetCustomDomain(), cache2.GetNodeCustomDomain(host.NodeCode)),
			CustomDomain:        host.CustomDomain,
			CustomCert:          host.CustomCert,
			CustomKey:           crypto.DecryptSafe(host.CustomKey, global.Config.Encrypt.Key),
			CustomForceHttps:    host.CustomForceHttps,
			CustomDomainMatcher: host.CustomDomainMatcher,
			CertCode:            host.CertCode,
			CustomEnable:        utils.TrinaryOperation(cache2.GetNodeCustomDomain(host.NodeCode), 1, 2),
			Node: ItemNode{
				Code: host.NodeCode,
				Name: host.Node.Name,
				Address: func() string {
					address, _ := host.Node.GetAddress()
					return address
				}(),
				Online:             utils.TrinaryOperation(cache2.GetNodeOnline(host.NodeCode), 1, 2),
				Domain:             host.Node.Domain,
				CustomDomain:       utils.TrinaryOperation(cache2.GetNodeCustomDomain(host.NodeCode), 1, 2),
				AllowDomainMatcher: host.Node.AllowDomainMatcher,
				MaxPoolCount:       host.Node.MaxPoolCount,
			},
			Client: ItemClient{
				Code:   host.ClientCode,
				Name:   host.Client.Name,
				Online: utils.TrinaryOperation(cache2.GetClientOnline(host.ClientCode), 1, 2),
			},
			Config: ItemConfig{
				ChargingType: host.ChargingType,
				Cycle:        host.Cycle,
				Amount:       host.Amount.String(),
				Limiter:      host.Limiter,
				LimitTotal:   host.LimitTotal,
				RLimiter:     host.RLimiter,
				ConnRate:     host.ConnRate,
				//CLimiter:     host.CLimiter,
				ExpAt: time.Unix(host.ExpAt, 0).Format(time.DateTime),
			},
			Enable:                host.Enable,
			Status:                host.Status,
			WarnMsg:               warn_msg.GetHostWarnMsg(*host),
			CreatedAt:             host.CreatedAt.Format(time.DateTime),
			InputBytes:            obsInfo.InputBytes,
			OutputBytes:           obsInfo.OutputBytes,
			WhiteEnable:           host.WhiteEnable,
			WhiteList:             host.GetWhiteList(),
			BlackEnable:           host.BlackEnable,
			BlackList:             host.GetBlackList(),
			UseEncryption:         host.UseEncryption,
			UseCompression:        host.UseCompression,
			PoolCount:             host.PoolCount,
			Locations:             host.GetLocations(),
			HostHeaderRewrite:     host.HostHeaderRewrite,
			LoadBalancerGroup:     host.LoadBalancerGroup,
			LoadBalancerGroupCode: host.LoadBalancerGroupCode,
			LoadBalancerGroupName: groupName(db, host.LoadBalancerGroupCode),
			HealthCheckType:       host.HealthCheckType,
			HealthCheckPath:       host.HealthCheckPath,
			HealthCheckInterval:   host.HealthCheckInterval,
			HealthCheckTimeout:    host.HealthCheckTimeout,
			HealthCheckMaxFailed:  host.HealthCheckMaxFailed,
		})
	}
	return list, total
}

// groupName 解析托管组展示名（密钥不返回用户）。
func groupName(db *query.Query, groupCode string) string {
	if groupCode == "" {
		return ""
	}
	group, _ := db.GostLoadBalancerGroup.Where(db.GostLoadBalancerGroup.Code.Eq(groupCode)).First()
	if group == nil {
		return ""
	}
	return group.Name
}
