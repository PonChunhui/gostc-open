package sms

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

// Send 通过spug推送平台发送短信验证码
// token: 推送Token；phone: 11位手机号；code: 验证码；minutes: 有效时长(分钟)
// 短信内容由平台固定：您的验证码是${code}，${number}分钟内有效，如非本人操作请忽略。
func Send(token, phone, code string, minutes int) error {
	if token == "" {
		return errors.New("短信推送Token未配置")
	}
	api := fmt.Sprintf("https://push.spug.cc/sms/%s?to=%s&code=%s&number=%d",
		url.PathEscape(token), url.QueryEscape(phone), url.QueryEscape(code), minutes)
	client := &http.Client{Timeout: time.Second * 10}
	resp, err := client.Get(api)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("短信发送失败，HTTP状态码：%d", resp.StatusCode)
	}
	// 平台响应信封 {"data":..., "error":"..."}，error非空表示失败
	var result struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(body, &result); err == nil && result.Error != "" {
		return errors.New(result.Error)
	}
	return nil
}
