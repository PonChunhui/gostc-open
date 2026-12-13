package service

import (
	"errors"
	"strconv"
	"time"

	"github.com/shopspring/decimal"
	"server/model"
	"server/pkg/bean"
	"server/pkg/jwt"
	"server/repository"
	paycommon "server/service/common/pay"
	catalog "server/service/common/traffic"
)

type CreateReq struct {
	Amount     string `json:"amount" binding:"required"`
	Kind       string `json:"kind"`
	TargetCode string `json:"targetCode"` // kind=group 时为套餐商品(SystemPlan)编号
	Provider   string `json:"provider" binding:"required"`
	Channel    string `json:"channel"`  // 聚合渠道(0qpz)必填：wxpay/alipay
	IsMobile   int    `json:"isMobile"` // 微信内移动端标识（仅 wxpay 生效）
	Subject    string `json:"subject"`
}

type CreateResp struct {
	Code    string `json:"code"`
	PayURL  string `json:"payUrl"`
	PayMode string `json:"payMode"` // redirect/qrcode
	Channel string `json:"channel"`
	Amount  string `json:"amount"`
}

func (s *service) Create(claims jwt.Claims, req CreateReq) (CreateResp, error) {
	amount, err := decimal.NewFromString(req.Amount)
	if err != nil || !amount.IsPositive() {
		return CreateResp{}, errors.New("金额无效")
	}
	if amount.Exponent() < -2 {
		return CreateResp{}, errors.New("金额最多两位小数")
	}
	provider, ok := paycommon.Get(req.Provider)
	if !ok {
		return CreateResp{}, errors.New("支付渠道不存在")
	}
	if !paycommon.Enabled(req.Provider) {
		return CreateResp{}, errors.New("该支付渠道未启用")
	}
	if !provider.Available() {
		return CreateResp{}, errors.New("该支付渠道暂不可用，请选择其他渠道")
	}
	if req.Provider == "0qpz" {
		if req.Channel != "wxpay" && req.Channel != "alipay" {
			return CreateResp{}, errors.New("请选择微信或支付宝支付方式")
		}
		if amount.GreaterThan(decimal.NewFromInt(100000)) {
			return CreateResp{}, errors.New("超出单笔限额(100000元)")
		}
	}
	kind := req.Kind
	if kind == "" {
		kind = model.ORDER_KIND_RECHARGE
	}
	if kind != model.ORDER_KIND_RECHARGE && kind != model.ORDER_KIND_GROUP && kind != model.ORDER_KIND_TRAFFIC {
		return CreateResp{}, errors.New("订单类型无效")
	}

	db, _, _ := repository.Get("")
	order := &model.SystemOrder{
		UserCode: claims.Code,
		Kind:     kind,
		Amount:   amount,
		Provider: req.Provider,
		Channel:  req.Channel,
		IsMobile: req.IsMobile,
		Status:   model.ORDER_STATUS_PENDING,
		ExpAt:    time.Now().Add(30 * time.Minute).Unix(),
	}
	subject := req.Subject
	if kind == model.ORDER_KIND_GROUP {
		// 套餐购买：服务端权威校验商品与定价，快照目标组/时长，结算不受商品后续变更影响。
		if req.TargetCode == "" {
			return CreateResp{}, errors.New("购买套餐需指定套餐商品")
		}
		plan, _ := db.SystemPlan.Where(
			db.SystemPlan.Code.Eq(req.TargetCode),
			db.SystemPlan.Status.Eq(model.PLAN_STATUS_ON),
		).First()
		if plan == nil {
			return CreateResp{}, errors.New("套餐商品不存在或已下架")
		}
		if !amount.Equal(plan.Price) {
			return CreateResp{}, errors.New("金额与套餐定价不一致")
		}
		if group, _ := db.SystemUserGroup.Where(db.SystemUserGroup.Code.Eq(plan.GroupCode)).First(); group == nil {
			return CreateResp{}, errors.New("套餐目标用户组不存在")
		}
		order.TargetCode = plan.Code
		order.GroupCode = plan.GroupCode
		order.DurationDays = plan.DurationDays
		if subject == "" {
			subject = plan.Name
		}
	} else if kind == model.ORDER_KIND_TRAFFIC {
		// 流量包：档位目录（DB 优先/配置兜底），验目录价，快照 GB 与有效期。
		pack := catalog.Resolve(db, req.TargetCode)
		if pack == nil {
			return CreateResp{}, errors.New("流量包档位不存在或已下架")
		}
		if !amount.Equal(pack.Price) {
			return CreateResp{}, errors.New("金额与流量包定价不一致")
		}
		order.PackGB = pack.GB
		order.DurationDays = catalog.ValidDays()
		if subject == "" {
			subject = "流量包 " + strconv.Itoa(pack.GB) + "GB"
		}
	} else if subject == "" {
		subject = "账户充值"
	}
	order.Subject = subject

	if err := db.SystemOrder.Create(order); err != nil {
		return CreateResp{}, errors.New("创建订单失败")
	}
	result, err := provider.CreateOrder(order)
	if err != nil {
		_, _ = db.SystemOrder.Where(db.SystemOrder.Code.Eq(order.Code)).UpdateSimple(db.SystemOrder.Status.Value(model.ORDER_STATUS_FAILED))
		return CreateResp{}, err
	}
	// 持久化支付链接/形态/平台订单号，供订单列表「去支付」与查单/退款使用。
	_, _ = db.SystemOrder.Where(db.SystemOrder.Code.Eq(order.Code)).UpdateSimple(
		db.SystemOrder.PayUrl.Value(result.PayURL),
		db.SystemOrder.PayMode.Value(result.PayMode),
		db.SystemOrder.GatewayOrderNo.Value(result.GatewayOrderNo),
	)
	return CreateResp{Code: order.Code, PayURL: result.PayURL, PayMode: result.PayMode, Channel: order.Channel, Amount: amount.String()}, nil
}

type QueryReq struct {
	Code string `json:"code" binding:"required"`
}

func (s *service) Query(claims jwt.Claims, req QueryReq) (*model.SystemOrder, error) {
	db, _, _ := repository.Get("")
	order, err := db.SystemOrder.Where(db.SystemOrder.Code.Eq(req.Code), db.SystemOrder.UserCode.Eq(claims.Code)).First()
	if err != nil {
		return nil, errors.New("订单不存在")
	}
	// 回调丢失补偿：待支付订单主动查单
	if order.Status == model.ORDER_STATUS_PENDING {
		if provider, ok := paycommon.Get(order.Provider); ok {
			if status, tradeNo, qerr := provider.QueryOrder(order); qerr == nil && status == model.ORDER_STATUS_PAID {
				_ = SettleOrder(order.Code, tradeNo, order.Amount)
				order, _ = db.SystemOrder.Where(db.SystemOrder.Code.Eq(req.Code)).First()
			}
		}
	}
	if order != nil && order.Status != model.ORDER_STATUS_PENDING {
		order.PayUrl = "" // 仅待支付订单回显支付链接
	}
	return order, nil
}

type PageReq struct {
	bean.PageParam
	Status *int `json:"status"` // nil=全部；0待支付1已支付2关闭3失败
}

func (s *service) Page(claims jwt.Claims, req PageReq) ([]*model.SystemOrder, int64) {
	db, _, _ := repository.Get("")
	q := db.SystemOrder.Where(db.SystemOrder.UserCode.Eq(claims.Code)).Order(db.SystemOrder.Id.Desc())
	if req.Status != nil {
		q = q.Where(db.SystemOrder.Status.Eq(*req.Status))
	}
	list, total, _ := q.FindByPage(req.GetOffset(), req.GetLimit())
	return list, total
}
