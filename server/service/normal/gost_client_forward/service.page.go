package service

import (
	"gorm.io/gen"
	"server/pkg/bean"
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
	Code                  string        `json:"code"`
	Name                  string        `json:"name"`
	TargetIp              string        `json:"targetIp"`
	TargetPort            string        `json:"targetPort"`
	ProxyProtocol         int           `json:"proxyProtocol"`
	Port                  string        `json:"port"`
	Node                  ItemNode      `json:"node"`
	Client                ItemClient    `json:"client"`
	Config                ItemConfig    `json:"config"`
	Enable                int           `json:"enable"`
	Status                int           `json:"status"`
	WarnMsg               string        `json:"warnMsg"`
	CreatedAt             string        `json:"createdAt"`
	InputBytes            int64         `json:"inputBytes"`
	OutputBytes           int64         `json:"outputBytes"`
	MatcherEnable         int           `json:"matcherEnable"`
	Matchers              []ItemMatcher `json:"matchers"`
	TcpMatcher            ItemMatcher   `json:"tcpMatcher"`
	SSHMatcher            ItemMatcher   `json:"sshMatcher"`
	WhiteEnable           int           `json:"whiteEnable"`
	WhiteList             []string      `json:"whiteList"`
	BlackEnable           int           `json:"blackEnable"`
	BlackList             []string      `json:"blackList"`
	UseEncryption         int           `json:"useEncryption"`
	UseCompression        int           `json:"useCompression"`
	PoolCount             int           `json:"poolCount"`
	Multiplexer           string        `json:"multiplexer"`
	RouteByHTTPUser       string        `json:"routeByHTTPUser"`
	BandwidthLimit        string        `json:"bandwidthLimit"`
	BandwidthMode         string        `json:"bandwidthMode"`
	PortRange             string        `json:"portRange"`
	LoadBalancerGroup     string        `json:"loadBalancerGroup"`
	LoadBalancerGroupCode string        `json:"loadBalancerGroupCode"`
	LoadBalancerGroupName string        `json:"loadBalancerGroupName"`
	HealthCheckType       string        `json:"healthCheckType"`
	HealthCheckPath       string        `json:"healthCheckPath"`
	HealthCheckInterval   int           `json:"healthCheckInterval"`
	HealthCheckTimeout    int           `json:"healthCheckTimeout"`
	HealthCheckMaxFailed  int           `json:"healthCheckMaxFailed"`
}

type ItemMatcher struct {
	Host       string `json:"host"`
	TargetIp   string `json:"targetIp"`
	TargetPort string `json:"targetPort"`
}

type ItemClient struct {
	Name   string `json:"name"`
	Code   string `json:"code"`
	Online int    `json:"online"`
}

type ItemNode struct {
	Code             string `json:"code"`
	Name             string `json:"name"`
	Address          string `json:"address"`
	Online           int    `json:"online"`
	ForwardPorts     string `json:"forwardPorts"`
	MaxPoolCount     int    `json:"maxPoolCount"`
	SshGateway       int    `json:"sshGateway"`       // 1=节点开启SSH隧道网关
	SshPort          int    `json:"sshPort"`          // SSH隧道网关端口
	AllowMultiplexer int    `json:"allowMultiplexer"` // 1=节点允许复用器
	AllowPortRange   int    `json:"allowPortRange"`   // 1=节点允许范围端口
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
		db.GostClientForward.UserCode.Eq(claims.Code),
	}
	if req.Name != "" {
		where = append(where, db.GostClientForward.Name.Like("%"+req.Name+"%"))
	}
	if req.Enable > 0 {
		where = append(where, db.GostClientForward.Enable.Eq(req.Enable))
	}
	if req.ClientCode != "" {
		where = append(where, db.GostClientForward.ClientCode.Eq(req.ClientCode))
	}
	forwards, total, _ := db.GostClientForward.Preload(
		db.GostClientForward.User,
		db.GostClientForward.Client,
		db.GostClientForward.Node,
	).Where(where...).Order(db.GostClientForward.Id.Desc()).FindByPage(req.GetOffset(), req.GetLimit())
	for _, forward := range forwards {
		//var mathcers []ItemMatcher
		//for _, item := range forward.GetMatcher() {
		//	mathcers = append(mathcers, ItemMatcher{
		//		Host:       item.Host,
		//		TargetIp:   item.TargetIp,
		//		TargetPort: item.TargetPort,
		//	})
		//}
		//tcpIp, tcpPort := forward.GetTcpMatcher()
		//sshIp, sshPort := forward.GetSSHMatcher()
		obsInfo := cache2.GetTunnelObsDateRange(cache2.MONTH_DATEONLY_LIST, forward.Code)
		list = append(list, Item{
			Code:          forward.Code,
			Name:          forward.Name,
			TargetIp:      forward.TargetIp,
			TargetPort:    forward.TargetPort,
			ProxyProtocol: forward.ProxyProtocol,
			Port:          forward.Port,
			Node: ItemNode{
				Code: forward.NodeCode,
				Name: forward.Node.Name,
				Address: func() string {
					address, _ := forward.Node.GetAddress()
					return address
				}(),
				Online:           utils.TrinaryOperation(cache2.GetNodeOnline(forward.NodeCode), 1, 2),
				ForwardPorts:     forward.Node.ForwardPorts,
				MaxPoolCount:     forward.Node.MaxPoolCount,
				SshGateway:       forward.Node.SshGateway,
				SshPort:          forward.Node.SshPort,
				AllowMultiplexer: forward.Node.AllowMultiplexer,
				AllowPortRange:   forward.Node.AllowPortRange,
			},
			Client: ItemClient{
				Code:   forward.ClientCode,
				Name:   forward.Client.Name,
				Online: utils.TrinaryOperation(cache2.GetClientOnline(forward.ClientCode), 1, 2),
			},
			Config: ItemConfig{
				ChargingType: forward.ChargingType,
				Cycle:        forward.Cycle,
				Amount:       forward.Amount.String(),
				Limiter:      forward.Limiter,
				LimitTotal:   forward.LimitTotal,
				RLimiter:     forward.RLimiter,
				ConnRate:     forward.ConnRate,
				//CLimiter:     forward.CLimiter,
				ExpAt: time.Unix(forward.ExpAt, 0).Format(time.DateTime),
			},
			Enable:      forward.Enable,
			Status:      forward.Status,
			WarnMsg:     warn_msg.GetForwardWarnMsg(*forward),
			CreatedAt:   forward.CreatedAt.Format(time.DateTime),
			InputBytes:  obsInfo.InputBytes,
			OutputBytes: obsInfo.OutputBytes,
			//MatcherEnable: forward.MatcherEnable,
			//Matchers: mathcers,
			//TcpMatcher: ItemMatcher{
			//	TargetIp:   tcpIp,
			//	TargetPort: tcpPort,
			//},
			//SSHMatcher: ItemMatcher{
			//	TargetIp:   sshIp,
			//	TargetPort: sshPort,
			//},
			WhiteEnable:           forward.WhiteEnable,
			WhiteList:             forward.GetWhiteList(),
			BlackEnable:           forward.BlackEnable,
			BlackList:             forward.GetBlackList(),
			UseEncryption:         forward.UseEncryption,
			UseCompression:        forward.UseCompression,
			PoolCount:             forward.PoolCount,
			Multiplexer:           forward.Multiplexer,
			RouteByHTTPUser:       forward.RouteByHTTPUser,
			BandwidthLimit:        forward.BandwidthLimit,
			BandwidthMode:         forward.BandwidthMode,
			PortRange:             forward.PortRange,
			LoadBalancerGroup:     forward.LoadBalancerGroup,
			LoadBalancerGroupCode: forward.LoadBalancerGroupCode,
			LoadBalancerGroupName: groupName(db, forward.LoadBalancerGroupCode),
			HealthCheckType:       forward.HealthCheckType,
			HealthCheckPath:       forward.HealthCheckPath,
			HealthCheckInterval:   forward.HealthCheckInterval,
			HealthCheckTimeout:    forward.HealthCheckTimeout,
			HealthCheckMaxFailed:  forward.HealthCheckMaxFailed,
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
