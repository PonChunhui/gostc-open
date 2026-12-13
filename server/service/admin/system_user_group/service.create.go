package service

import (
	"errors"
	"go.uber.org/zap"
	"server/model"
	"server/repository"
)

type CreateReq struct {
	IndexValue   int    `json:"indexValue" label:"排序"`
	Name         string `binding:"required" json:"name" label:"名称"`
	Remark       string `json:"remark" label:"备注"`
	NodeCodes    string `json:"nodeCodes" label:"允许节点"`
	ConfigCodes  string `json:"configCodes" label:"允许套餐"`
	TunnelLimit  int    `json:"tunnelLimit" label:"隧道数量上限"`
	MonthTraffic int    `json:"monthTraffic" label:"每月流量上限GB"`
	Limiter      int    `json:"limiter" label:"速率Mbps"`
	RLimiter     int    `json:"rLimiter" label:"并发数"`
	ConnRate     int    `json:"connRate" label:"连接速率"`
	CLimiter     int    `json:"cLimiter" label:"连接数"`
}

func (service *service) Create(req CreateReq) error {
	db, _, log := repository.Get("")
	group, _ := db.SystemUserGroup.Where(db.SystemUserGroup.Name.Eq(req.Name)).First()
	if group != nil {
		return errors.New("该用户组名称已被使用")
	}
	group = &model.SystemUserGroup{
		IndexValue:   req.IndexValue,
		Name:         req.Name,
		Remark:       req.Remark,
		NodeCodes:    req.NodeCodes,
		ConfigCodes:  req.ConfigCodes,
		TunnelLimit:  req.TunnelLimit,
		MonthTraffic: req.MonthTraffic,
		Limiter:      req.Limiter,
		RLimiter:     req.RLimiter,
		ConnRate:     req.ConnRate,
		CLimiter:     req.CLimiter,
	}
	if err := db.SystemUserGroup.Create(group); err != nil {
		log.Error("新增用户组失败", zap.Error(err))
		return errors.New("操作失败")
	}
	// IndexValue 带 default:1000，GORM Create 省略零值；用 req 值显式落库。
	if _, err := db.SystemUserGroup.Where(db.SystemUserGroup.Code.Eq(group.Code)).UpdateSimple(
		db.SystemUserGroup.IndexValue.Value(req.IndexValue),
	); err != nil {
		return errors.New("操作失败")
	}
	return nil
}
