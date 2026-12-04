package service

import (
	"errors"
	"go.uber.org/zap"
	"server/pkg/jwt"
	"server/repository"
	"server/repository/query"
	"server/service/common/tunnel_adv"
	"server/service/engine"
)

// AdvancedReq 端口转发的 frp 高级能力（复用器/HTTP用户路由/范围端口/负载均衡/健康检查）。
// 带宽已收归套餐统一限制，用户侧不再自定义（BandwidthLimit/BandwidthMode 移除）。
type AdvancedReq struct {
	Code                 string `binding:"required" json:"code"`
	Multiplexer          string `json:"multiplexer"`
	RouteByHTTPUser      string `json:"routeByHTTPUser"`
	PortRange            string `json:"portRange"`
	LoadBalancerGroup    string `json:"loadBalancerGroup"`
	LoadBalancerGroupKey string `json:"loadBalancerGroupKey"`
	HealthCheckType      string `json:"healthCheckType"`
	HealthCheckPath      string `json:"healthCheckPath"`
	HealthCheckInterval  int    `json:"healthCheckInterval"`
	HealthCheckTimeout   int    `json:"healthCheckTimeout"`
	HealthCheckMaxFailed int    `json:"healthCheckMaxFailed"`
}

func (service *service) Advanced(claims jwt.Claims, req AdvancedReq) error {
	db, _, log := repository.Get("")
	if err := tunnel_adv.ValidateMultiplexer(req.Multiplexer); err != nil {
		return err
	}
	if err := tunnel_adv.ValidatePortRange(req.PortRange); err != nil {
		return err
	}
	if err := tunnel_adv.ValidateHealthCheck(req.HealthCheckType, req.HealthCheckPath, req.HealthCheckInterval, req.HealthCheckTimeout, req.HealthCheckMaxFailed); err != nil {
		return err
	}
	return db.Transaction(func(tx *query.Query) error {
		forward, _ := tx.GostClientForward.Preload(tx.GostClientForward.Node).Where(
			tx.GostClientForward.UserCode.Eq(claims.Code),
			tx.GostClientForward.Code.Eq(req.Code),
		).First()
		if forward == nil {
			return errors.New("操作失败")
		}
		// 节点级策略校验：节点禁止时拒绝设置对应能力。
		if req.Multiplexer != "" && forward.Node.AllowMultiplexer != 1 {
			return errors.New("该节点未开放复用器")
		}
		if req.PortRange != "" && forward.Node.AllowPortRange != 1 {
			return errors.New("该节点未开放范围端口")
		}
		forward.Multiplexer = req.Multiplexer
		forward.RouteByHTTPUser = req.RouteByHTTPUser
		forward.PortRange = req.PortRange
		forward.LoadBalancerGroup = req.LoadBalancerGroup
		forward.LoadBalancerGroupKey = req.LoadBalancerGroupKey
		forward.HealthCheckType = req.HealthCheckType
		forward.HealthCheckPath = req.HealthCheckPath
		forward.HealthCheckInterval = req.HealthCheckInterval
		forward.HealthCheckTimeout = req.HealthCheckTimeout
		forward.HealthCheckMaxFailed = req.HealthCheckMaxFailed
		if err := tx.GostClientForward.Save(forward); err != nil {
			log.Error("修改端口转发高级配置失败", zap.Error(err))
			return errors.New("操作失败")
		}
		engine.ClientForwardConfig(tx, forward.Code)
		return nil
	})
}
