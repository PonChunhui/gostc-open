package service

import (
	"time"

	"server/repository"
	cache2 "server/repository/cache"
)

// TrendResp 工作台趋势数据（只读聚合，复用既有观测缓存与订单表，不新增业务字段）：
//
//	WeeklyTraffic 近 7 天全站出入流量（按节点观测缓存汇总）
//	Recharge      近 15 天充值金额（按支付日期聚合，仅统计已支付订单）
//	Income        收入四指标：总/本月/本周/今日
type TrendResp struct {
	WeeklyTraffic []DayTraffic  `json:"weeklyTraffic"`
	Recharge      []DayRecharge `json:"recharge"`
	Income        Income        `json:"income"`
}

type DayTraffic struct {
	Date   string `json:"date"` // MM-DD
	Input  int64  `json:"input"`
	Output int64  `json:"output"`
	Total  int64  `json:"total"`
}

type DayRecharge struct {
	Date   string  `json:"date"`   // MM-DD
	Amount float64 `json:"amount"` // 元
}

type Income struct {
	Total float64 `json:"total"`
	Month float64 `json:"month"`
	Week  float64 `json:"week"`
	Day   float64 `json:"day"`
}

func (service *service) Trend() (result TrendResp) {
	db, _, _ := repository.Get("")
	var nodeCodes []string
	_ = db.GostNode.Pluck(db.GostNode.Code, &nodeCodes)

	now := time.Now()
	loc := now.Location()
	// 近 7 天流量（含今日）
	result.WeeklyTraffic = make([]DayTraffic, 0, 7)
	for i := 6; i >= 0; i-- {
		day := now.AddDate(0, 0, -i)
		dateOnly := day.Format(time.DateOnly)
		var in, out int64
		for _, code := range nodeCodes {
			obs := cache2.GetNodeObs(dateOnly, code)
			in += obs.InputBytes
			out += obs.OutputBytes
		}
		result.WeeklyTraffic = append(result.WeeklyTraffic, DayTraffic{
			Date: day.Format("01-02"), Input: in, Output: out, Total: in + out,
		})
	}

	// 近 15 天充值金额（已支付订单按支付日期聚合）
	start := now.AddDate(0, 0, -14).Format(time.DateOnly)
	orders, _ := db.SystemOrder.Where(
		db.SystemOrder.Status.Eq(1),
		db.SystemOrder.PayAt.Gt(0),
	).Find()
	dayAmount := make(map[string]float64)
	var total, month, week, today float64
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loc).Unix()
	weekStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc).AddDate(0, 0, -int(now.Weekday())+1).Unix()
	if now.Weekday() == time.Sunday {
		weekStart = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc).AddDate(0, 0, -6).Unix()
	}
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc).Unix()
	for _, o := range orders {
		amt, _ := o.Amount.Float64()
		total += amt
		if o.PayAt >= monthStart {
			month += amt
		}
		if o.PayAt >= weekStart {
			week += amt
		}
		if o.PayAt >= todayStart {
			today += amt
		}
		payDate := time.Unix(o.PayAt, 0).Format(time.DateOnly)
		if payDate >= start {
			dayAmount[payDate] += amt
		}
	}
	result.Recharge = make([]DayRecharge, 0, 15)
	for i := 14; i >= 0; i-- {
		day := now.AddDate(0, 0, -i)
		dateOnly := day.Format(time.DateOnly)
		result.Recharge = append(result.Recharge, DayRecharge{
			Date: day.Format("01-02"), Amount: round2(dayAmount[dateOnly]),
		})
	}
	result.Income = Income{Total: round2(total), Month: round2(month), Week: round2(week), Day: round2(today)}
	return result
}

func round2(v float64) float64 {
	return float64(int64(v*100+0.5)) / 100
}
