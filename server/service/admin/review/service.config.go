package service

import (
	"errors"
	"server/model"
	"server/pkg/bean"
	"server/repository"
	"server/repository/query"
	"strings"
	"time"
)

// ConfigPageReq 审查配置分页筛选。
type ConfigPageReq struct {
	bean.PageParam
	Name   string `json:"name"`
	Enable int    `json:"enable"`
}

// ConfigItem 审查配置列表项（keywords 为换行分隔字符串）。
type ConfigItem struct {
	Code           string   `json:"code"`
	Name           string   `json:"name"`
	Keywords       string   `json:"keywords"`
	Action         int      `json:"action"`
	ScopeNodeCodes []string `json:"scopeNodeCodes"`
	IsDefault      int      `json:"isDefault"`
	Enable         int      `json:"enable"`
	Description    string   `json:"description"`
	CreatedAt      string   `json:"createdAt"`
}

// ConfigReq 创建/更新审查配置（更新为全量覆盖）。
type ConfigReq struct {
	Code           string   `json:"code"`
	Name           string   `json:"name" binding:"required"`
	Keywords       string   `json:"keywords" binding:"required"`
	Action         int      `json:"action"`
	ScopeNodeCodes []string `json:"scopeNodeCodes"`
	IsDefault      int      `json:"isDefault"`
	Enable         int      `json:"enable"`
	Description    string   `json:"description"`
}

// normalizeKeywords 去重去空；≤1000 条、每条 ≤100 字符。
func normalizeKeywords(raw string) ([]string, error) {
	var (
		list = make([]string, 0)
		seen = make(map[string]struct{})
	)
	for _, line := range strings.Split(raw, "\n") {
		kw := strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if kw == "" {
			continue
		}
		if len([]rune(kw)) > 100 {
			return nil, errors.New("单个关键词不能超过100字符")
		}
		if _, ok := seen[kw]; ok {
			continue
		}
		seen[kw] = struct{}{}
		list = append(list, kw)
	}
	if len(list) == 0 {
		return nil, errors.New("请至少填写一个关键词")
	}
	if len(list) > 1000 {
		return nil, errors.New("关键词不能超过1000条")
	}
	return list, nil
}

func validAction(action int) bool {
	return action == model.REVIEW_ACTION_RECORD || action == model.REVIEW_ACTION_BAN
}

func (s *service) PageConfig(req ConfigPageReq) (list []ConfigItem, total int64) {
	db, _, _ := repository.Get("")
	q := db.SystemReviewConfig.Where().Order(db.SystemReviewConfig.Id.Desc())
	if req.Name != "" {
		q = q.Where(db.SystemReviewConfig.Name.Like("%" + req.Name + "%"))
	}
	if req.Enable > 0 {
		q = q.Where(db.SystemReviewConfig.Enable.Eq(req.Enable))
	}
	configs, total, _ := q.FindByPage(req.GetOffset(), req.GetLimit())
	for _, c := range configs {
		list = append(list, ConfigItem{
			Code: c.Code, Name: c.Name, Keywords: c.Keywords, Action: c.Action,
			ScopeNodeCodes: c.GetScopeNodeCodes(), IsDefault: c.IsDefault, Enable: c.Enable,
			Description: c.Description, CreatedAt: c.CreatedAt.Format(time.DateTime),
		})
	}
	return list, total
}

// CreateConfig 创建配置，返回自动生成的编号（审查器 -code 凭据）。
func (s *service) CreateConfig(req ConfigReq) (string, error) {
	keywords, err := normalizeKeywords(req.Keywords)
	if err != nil {
		return "", err
	}
	if req.Action == 0 {
		req.Action = model.REVIEW_ACTION_RECORD
	}
	if !validAction(req.Action) {
		return "", errors.New("动作错误")
	}
	if req.Enable != 0 && req.Enable != 1 {
		req.Enable = 1
	}
	cfg := &model.SystemReviewConfig{
		Name: req.Name, Keywords: strings.Join(keywords, "\n"), Action: req.Action,
		ScopeNodeCodes: model.MarshalStringList(req.ScopeNodeCodes),
		IsDefault:      req.IsDefault, Enable: req.Enable, Description: req.Description,
	}
	db, _, _ := repository.Get("")
	err = db.Transaction(func(tx *query.Query) error {
		if cfg.IsDefault == 1 {
			if _, err := tx.SystemReviewConfig.Where(tx.SystemReviewConfig.IsDefault.Eq(1)).
				UpdateSimple(tx.SystemReviewConfig.IsDefault.Value(0)); err != nil {
				return err
			}
		}
		if err := tx.SystemReviewConfig.Create(cfg); err != nil {
			return err
		}
		if req.Enable == 0 {
			// Create 同样省略零值 default 列，显式置停用，避免「创建即启用」违背入参。
			if _, err := tx.SystemReviewConfig.Where(tx.SystemReviewConfig.Code.Eq(cfg.Code)).
				UpdateSimple(tx.SystemReviewConfig.Enable.Value(0)); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return "", errors.New("创建失败")
	}
	return cfg.Code, nil
}

// UpdateConfig 全量覆盖更新。
func (s *service) UpdateConfig(req ConfigReq) error {
	if req.Code == "" {
		return errors.New("缺少配置编号")
	}
	keywords, err := normalizeKeywords(req.Keywords)
	if err != nil {
		return err
	}
	if !validAction(req.Action) {
		return errors.New("动作错误")
	}
	if req.Enable != 0 && req.Enable != 1 {
		return errors.New("启用状态错误")
	}
	db, _, _ := repository.Get("")
	return db.Transaction(func(tx *query.Query) error {
		cfg, err := tx.SystemReviewConfig.Where(tx.SystemReviewConfig.Code.Eq(req.Code)).First()
		if err != nil || cfg == nil {
			return errors.New("配置不存在")
		}
		if cfg.AllowEdit == model.DENY_EDIT {
			return errors.New("该数据禁止修改")
		}
		if req.IsDefault == 1 {
			if _, err := tx.SystemReviewConfig.Where(tx.SystemReviewConfig.IsDefault.Eq(1), tx.SystemReviewConfig.Code.Neq(req.Code)).
				UpdateSimple(tx.SystemReviewConfig.IsDefault.Value(0)); err != nil {
				return err
			}
		}
		// 逐列显式更新：gorm-gen 的 Save 实为 upsert，会省略「零值且带 default 标签」的列
		// （如 enable=0、is_default=0），导致停用/取消默认无法落库；UpdateSimple 零值同样写入。
		_, err = tx.SystemReviewConfig.Where(tx.SystemReviewConfig.Code.Eq(req.Code)).UpdateSimple(
			tx.SystemReviewConfig.Name.Value(req.Name),
			tx.SystemReviewConfig.Keywords.Value(strings.Join(keywords, "\n")),
			tx.SystemReviewConfig.Action.Value(req.Action),
			tx.SystemReviewConfig.ScopeNodeCodes.Value(model.MarshalStringList(req.ScopeNodeCodes)),
			tx.SystemReviewConfig.IsDefault.Value(req.IsDefault),
			tx.SystemReviewConfig.Enable.Value(req.Enable),
			tx.SystemReviewConfig.Description.Value(req.Description),
			tx.SystemReviewConfig.UpdatedAt.Value(time.Now()),
		)
		return err
	})
}

// DeleteConfig 删除配置；审查器下轮拉取 401 后自行停止匹配并重试，不阻断。
func (s *service) DeleteConfig(code string) error {
	if code == "" {
		return errors.New("缺少配置编号")
	}
	db, _, _ := repository.Get("")
	_, err := db.SystemReviewConfig.Where(db.SystemReviewConfig.Code.Eq(code)).Delete()
	return err
}
