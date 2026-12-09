package service

import (
	"errors"
	"go.uber.org/zap"
	"server/model"
	"server/pkg/jwt"
	"server/pkg/utils"
	"server/repository"
	cache2 "server/repository/cache"
	"server/repository/query"
	"server/service/common/node_port"
	"server/service/common/node_rule"
	"server/service/engine"
)

// CreateReq 新建托管负载均衡组。tcp 组的共享端口由组拥有；http/https 组共享域名。
type CreateReq struct {
	Name      string   `binding:"required" json:"name" label:"组名称"`
	NodeCode  string   `binding:"required" json:"nodeCode" label:"节点编号"`
	Type      string   `binding:"required" json:"type" label:"类型"`
	Port      string   `json:"port"`
	Domain    string   `json:"domain"`
	Locations []string `json:"locations"`
	Remark    string   `json:"remark"`
}

func (service *service) Create(claims jwt.Claims, req CreateReq) error {
	db, _, log := repository.Get("")
	if req.Type != model.GOST_LB_TYPE_TCP && req.Type != model.GOST_LB_TYPE_HTTP && req.Type != model.GOST_LB_TYPE_HTTPS {
		return errors.New("负载均衡组类型错误")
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
		if req.Type == model.GOST_LB_TYPE_TCP {
			if node.Forward != 1 {
				return errors.New("该节点未启用端口转发功能")
			}
		} else if node.Web != 1 {
			return errors.New("该节点未启用域名解析功能")
		}
		if err := node_rule.VerifyAll(tx, user.Code, node.GetRules()); err != nil {
			return err
		}

		var port, domain string
		var locations []string
		if req.Type == model.GOST_LB_TYPE_TCP {
			if req.Port != "" {
				if !utils.ValidatePort(req.Port) {
					return errors.New("端口格式错误")
				}
				if !node_port.ValidPort(node.Code, req.Port, true) {
					return errors.New("端口未开放或已被占用")
				}
				if cache2.GetNodeOnline(node.Code) && engine.NodePortCheck(tx, node.Code, req.Port) != nil {
					return errors.New("端口已被占用")
				}
				port = req.Port
			} else {
				p, err := getGroupPort(tx, *node)
				if err != nil {
					return err
				}
				port = p
			}
			// 端口由组拥有：仅建一条 GostNodePort，成员隧道复用、不再单独分配。
			if err := tx.GostNodePort.Create(&model.GostNodePort{Port: port, NodeCode: node.Code}); err != nil {
				node_port.ReleasePort(node.Code, port)
				log.Error("负载均衡组端口冲突", zap.Error(err))
				return errors.New("操作失败")
			}
		} else {
			if !utils.ValidateDomain(req.Domain) {
				return errors.New("共享域名格式错误")
			}
			domain = req.Domain
			locations = req.Locations
		}

		group := model.GostLoadBalancerGroup{
			Name:     req.Name,
			NodeCode: node.Code,
			Type:     req.Type,
			Port:     port,
			Domain:   domain,
			GroupKey: utils.RandStr(32, utils.AllDict),
			UserCode: claims.Code,
			Enable:   1,
			Remark:   req.Remark,
		}
		group.SetLocations(locations)
		if err := tx.GostLoadBalancerGroup.Create(&group); err != nil {
			if req.Type == model.GOST_LB_TYPE_TCP {
				node_port.ReleasePort(node.Code, port)
				_, _ = tx.GostNodePort.Where(tx.GostNodePort.Port.Eq(port), tx.GostNodePort.NodeCode.Eq(node.Code)).Delete()
			}
			log.Error("新增负载均衡组失败", zap.Error(err))
			return errors.New("操作失败")
		}
		return nil
	})
}

// getGroupPort 为 tcp 组自动挑选一个可用共享端口（与端口转发自动分配同逻辑）。
func getGroupPort(tx *query.Query, node model.GostNode) (string, error) {
	for {
		port, err := node_port.GetPort(node.Code)
		if err != nil {
			return "", err
		}
		if !cache2.GetNodeOnline(node.Code) || engine.NodePortCheck(tx, node.Code, port) == nil {
			return port, nil
		}
	}
}
