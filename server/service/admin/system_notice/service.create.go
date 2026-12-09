package service

import (
	"errors"
	"server/model"
	"server/repository"
)

type CreateReq struct {
	Title      string `binding:"required" json:"title"`
	Content    string `binding:"required" json:"content"`
	Hidden     int    `binding:"required" json:"hidden"`
	IndexValue int    `json:"indexValue"`
}

func (service *service) Create(req CreateReq) error {
	db, _, _ := repository.Get("")
	notice := &model.SystemNotice{
		Title:      req.Title,
		Content:    req.Content,
		Hidden:     req.Hidden,
		IndexValue: req.IndexValue,
	}
	if err := db.SystemNotice.Create(notice); err != nil {
		return errors.New("操作失败")
	}
	// IndexValue 带 default:1000，GORM Create 省略零值；用 req 值显式落库。
	if _, err := db.SystemNotice.Where(db.SystemNotice.Code.Eq(notice.Code)).UpdateSimple(
		db.SystemNotice.IndexValue.Value(req.IndexValue),
	); err != nil {
		return errors.New("操作失败")
	}
	return nil
}
