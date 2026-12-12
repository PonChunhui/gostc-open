package service

import (
	"errors"
	"fmt"
	"go.uber.org/zap"
	"server/model"
	"server/pkg/jwt"
	"server/pkg/utils"
	"server/repository"
	cache2 "server/repository/cache"
	"server/repository/query"
	"server/service/common/bill"
	"server/service/common/node_load"
	"server/service/common/node_port"
	"server/service/common/node_rule"
	"server/service/common/user_group"
	"server/service/engine"
	"time"
)

type CreateReq struct {
	Name                  string `binding:"required" json:"name" label:"名称"`
	TargetIp              string `binding:"required" json:"targetIp" label:"内网IP"`
	TargetPort            string `binding:"required" json:"targetPort" label:"内网端口"`
	ProxyProtocol         int    `json:"proxyProtocol"`
	Port                  string `json:"port"`
	ClientCode            string `binding:"required" json:"clientCode" label:"客户端编号"`
	NodeCode              string `binding:"required" json:"nodeCode" label:"节点编号"`
	ConfigCode            string `binding:"required" json:"configCode" label:"套餐配置"`
	UseEncryption         int    `json:"useEncryption"`
	UseCompression        int    `json:"useCompression"`
	PoolCount             int    `json:"poolCount"`
	LoadBalancerGroupCode string `json:"loadBalancerGroupCode"`
}

func (service *service) Create(claims jwt.Claims, req CreateReq) (err error) {
	db, _, log := repository.Get("")
	if !utils.ValidateLocalIP(req.TargetIp) {
		return errors.New("内网IP格式错误")
	}
	if !utils.ValidatePort(req.TargetPort) {
		return errors.New("内网端口格式错误")
	}
	if req.Port != "" && !utils.ValidatePort(req.TargetPort) {
		return errors.New("远程端口格式错误")
	}

	var cfg model.SystemConfigGost
	cache2.GetSystemConfigGost(&cfg)
	if cfg.FuncForward != "1" {
		return errors.New("管理员未启用该功能")
	}

	return db.Transaction(func(tx *query.Query) error {
		user, _ := tx.SystemUser.Where(tx.SystemUser.Code.Eq(claims.Code)).First()
		if user == nil {
			return errors.New("用户错误")
		}

		node, _ := tx.GostNode.Where(tx.GostNode.Code.Eq(req.NodeCode)).First()
		if node == nil {
			return errors.New("节点错误")
		}
		if node.Forward != 1 {
			return errors.New("该节点未启用端口转发功能")
		}

		if err := node_rule.VerifyAll(tx, user.Code, node.GetRules()); err != nil {
			return err
		}
		if err := node_load.VerifyTunnelLimit(tx, node); err != nil {
			return err
		}

		cfg, _ := tx.GostNodeConfig.Where(
			tx.GostNodeConfig.Code.Eq(req.ConfigCode),
			tx.GostNodeConfig.NodeCode.Eq(node.Code),
		).First()
		if cfg == nil {
			return errors.New("套餐错误")
		}
		if err := user_group.VerifyCreate(tx, user.Code, req.NodeCode, req.ConfigCode); err != nil {
			return err
		}
		client, _ := tx.GostClient.Where(
			tx.GostClient.UserCode.Eq(claims.Code),
			tx.GostClient.Code.Eq(req.ClientCode),
		).First()
		if client == nil {
			return errors.New("客户端错误")
		}

		var expAt = time.Now().Unix()
		switch cfg.ChargingType {
		case model.GOST_CONFIG_CHARGING_CUCLE_DAY:
			expAt = time.Now().Add(time.Duration(cfg.Cycle) * 24 * time.Hour).Unix()
			if user.Amount.LessThan(cfg.Amount) {
				return errors.New("积分不足")
			}
			info, err := tx.SystemUser.Where(
				tx.SystemUser.Code.Eq(user.Code),
				tx.SystemUser.Version.Eq(user.Version),
			).UpdateSimple(
				tx.SystemUser.Amount.Value(user.Amount.Sub(cfg.Amount)),
				tx.SystemUser.Version.Value(user.Version+1),
			)
			if err != nil {
				log.Error("扣减积分失败", zap.Error(err))
				return errors.New("操作失败")
			}
			if info.RowsAffected == 0 {
				return errors.New("积分扣减冲突，请重试")
			}
			if err := bill.Write(tx, model.BILL_KIND_CONSUME, user.Code, "", cfg.Amount.Neg(), user.Amount.Sub(cfg.Amount), "创建端口转发 "+req.Name); err != nil {
				log.Error("写入消费账单失败", zap.Error(err))
				return errors.New("操作失败")
			}
		case model.GOST_CONFIG_CHARGING_ONLY_ONCE:
			if user.Amount.LessThan(cfg.Amount) {
				return errors.New("积分不足")
			}

			info, err := tx.SystemUser.Where(
				tx.SystemUser.Code.Eq(user.Code),
				tx.SystemUser.Version.Eq(user.Version),
			).UpdateSimple(
				tx.SystemUser.Amount.Value(user.Amount.Sub(cfg.Amount)),
				tx.SystemUser.Version.Value(user.Version+1),
			)
			if err != nil {
				log.Error("扣减积分失败", zap.Error(err))
				return errors.New("操作失败")
			}
			if info.RowsAffected == 0 {
				return errors.New("积分扣减冲突，请重试")
			}
			if err := bill.Write(tx, model.BILL_KIND_CONSUME, user.Code, "", cfg.Amount.Neg(), user.Amount.Sub(cfg.Amount), "创建端口转发 "+req.Name); err != nil {
				log.Error("写入消费账单失败", zap.Error(err))
				return errors.New("操作失败")
			}
		}

		var port = req.Port
		var groupCode string
		if req.LoadBalancerGroupCode != "" {
			group, _ := tx.GostLoadBalancerGroup.Where(
				tx.GostLoadBalancerGroup.Code.Eq(req.LoadBalancerGroupCode),
				tx.GostLoadBalancerGroup.UserCode.Eq(claims.Code),
			).First()
			if group == nil {
				return errors.New("负载均衡组不存在")
			}
			if group.Enable != 1 {
				return errors.New("负载均衡组已停用")
			}
			if group.Type != model.GOST_LB_TYPE_TCP {
				return errors.New("端口转发仅支持 TCP 负载均衡组")
			}
			if group.NodeCode != node.Code {
				return errors.New("负载均衡组与所选节点不一致")
			}
			// 共享端口由组拥有，成员复用，不单独分配、不新建 GostNodePort。
			port = group.Port
			groupCode = group.Code
		} else {
			if port == "" {
				port, err = GetPort(tx, *node)
				if err != nil {
					return err
				}
			} else {
				if !node_port.ValidPort(node.Code, req.Port, true) {
					return errors.New("端口未开放或已被占用")
				}
				if cache2.GetNodeOnline(req.NodeCode) {
					if !validPortAvailable(tx, node.Code, req.Port) {
						return errors.New("端口已被占用")
					}
				}
			}
			if err = tx.GostNodePort.Create(&model.GostNodePort{
				Port:     port,
				NodeCode: node.Code,
			}); err != nil {
				node_port.ReleasePort(node.Code, port)
				log.Error("端口转发，端口冲突", zap.Error(err))
				return errors.New("操作失败")
			}
		}

		var forward = model.GostClientForward{
			Name:                  req.Name,
			TargetIp:              req.TargetIp,
			TargetPort:            req.TargetPort,
			Port:                  port,
			ProxyProtocol:         req.ProxyProtocol,
			NodeCode:              req.NodeCode,
			ClientCode:            req.ClientCode,
			UserCode:              claims.Code,
			UseEncryption:         req.UseEncryption,
			UseCompression:        req.UseCompression,
			PoolCount:             req.PoolCount,
			LoadBalancerGroupCode: groupCode,
			GostClientConfig: model.GostClientConfig{
				ChargingType: cfg.ChargingType,
				Cycle:        cfg.Cycle,
				Amount:       cfg.Amount,
				Limiter:      cfg.Limiter,
				LimitTotal:   cfg.LimitTotal,
				RLimiter:     cfg.RLimiter,
				ConnRate:     cfg.ConnRate,
				//CLimiter:     cfg.CLimiter,
				ExpAt: expAt,
			},
		}
		if err = tx.GostClientForward.Create(&forward); err != nil {
			if groupCode == "" {
				node_port.ReleasePort(node.Code, port)
			}
			log.Error("新增用户端口转发失败", zap.Error(err))
			return errors.New("操作失败")
		}
		var auth = model.GostAuth{
			TunnelType: model.GOST_TUNNEL_TYPE_FORWARD,
			TunnelCode: forward.Code,
			User:       utils.RandStr(10, utils.AllDict),
			Password:   utils.RandStr(10, utils.AllDict),
		}
		if err = tx.GostAuth.Create(&auth); err != nil {
			if groupCode == "" {
				node_port.ReleasePort(node.Code, port)
			}
			log.Error("生成授权信息失败", zap.Error(err))
			return errors.New("操作失败")
		}
		cache2.SetGostAuth(auth.User, auth.Password, forward.Code)
		engine.ClientForwardConfig(tx, forward.Code)
		cache2.SetTunnelInfo(cache2.TunnelInfo{
			Code:        forward.Code,
			Type:        model.GOST_TUNNEL_TYPE_FORWARD,
			ClientCode:  forward.ClientCode,
			UserCode:    forward.UserCode,
			NodeCode:    forward.NodeCode,
			ChargingTye: forward.ChargingType,
			ExpAt:       forward.ExpAt,
			Limiter:     forward.Limiter,
			LimitTotal:  forward.LimitTotal,
		})
		return nil
	})
}

func validPortAvailable(tx *query.Query, nodeCode string, port string) bool {
	return engine.NodePortCheck(tx, nodeCode, port) == nil
}
func GetPort(tx *query.Query, node model.GostNode) (string, error) {
	for {
		port, err := node_port.GetPort(node.Code)
		if err != nil {
			return "", fmt.Errorf("failed to get port: %w", err)
		}
		// 判断版本，对离线节点，不检查端口
		if !cache2.GetNodeOnline(node.Code) || cache2.GetNodeVersion(node.Code) < "v1.1.7" {
			return port, nil
		}
		// 检测端口
		if validPortAvailable(tx, node.Code, port) {
			return port, nil
		}
		// 如果端口不可用，则继续循环
	}
}
