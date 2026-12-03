package middleware

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"server/pkg/bean"
	"server/repository"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

// reviewCodeWindow per-code 固定窗口限流（每分钟 300 次：配置拉取 30s 一次＋命中聚合上报，余量充足）。
type reviewCodeWindow struct {
	start int64
	count int
}

var reviewCodeLimiter = struct {
	sync.Mutex
	m map[string]*reviewCodeWindow
}{m: make(map[string]*reviewCodeWindow)}

func reviewCodeAllow(code string) bool {
	reviewCodeLimiter.Lock()
	defer reviewCodeLimiter.Unlock()
	now := time.Now().Unix()
	w := reviewCodeLimiter.m[code]
	if w == nil || now-w.start >= 60 {
		reviewCodeLimiter.m[code] = &reviewCodeWindow{start: now, count: 1}
		return true
	}
	w.count++
	return w.count <= 300
}

// ReviewCodeAuth 审查器开放接口鉴权：按配置编号（query code 或 body code）查启用中的审查配置。
// 通过后把配置注入上下文 "reviewConfig"；不存在/停用 → 401。
func ReviewCodeAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		code := c.Query("code")
		if code == "" && c.Request.Method == http.MethodPost && c.Request.Body != nil {
			body, err := io.ReadAll(io.LimitReader(c.Request.Body, 1<<20))
			if err == nil {
				c.Request.Body = io.NopCloser(bytes.NewReader(body))
				var probe struct {
					Code string `json:"code"`
				}
				if json.Unmarshal(body, &probe) == nil {
					code = probe.Code
				}
			}
		}
		if code == "" {
			reviewUnauthorized(c)
			return
		}
		if !reviewCodeAllow(code) {
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"code": bean.FAIL, "msg": "请求过于频繁"})
			return
		}
		db, _, _ := repository.Get("")
		cfg, err := db.SystemReviewConfig.Where(db.SystemReviewConfig.Code.Eq(code)).First()
		if err != nil || cfg == nil || cfg.Enable != 1 {
			reviewUnauthorized(c)
			return
		}
		c.Set("reviewConfig", cfg)
		c.Next()
	}
}

func reviewUnauthorized(c *gin.Context) {
	c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"code": bean.FAIL, "msg": "审查配置编号无效"})
}
