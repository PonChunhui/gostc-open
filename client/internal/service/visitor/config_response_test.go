package service

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestReadConfigResponse 校验配置拉取响应：非 200 / 空 body 必须报错，
// 防止旧服务端"200 空 body"被 YAML 解析成零值配置后静默重建 visitor。
func TestReadConfigResponse(t *testing.T) {
	cases := []struct {
		name    string
		status  int
		body    string
		wantErr bool
	}{
		{"正常YAML", http.StatusOK, "common:\n  serveraddr: node-a\n", false},
		{"403禁止", http.StatusForbidden, `{"code":1,"msg":"banned"}`, true},
		{"404缺失", http.StatusNotFound, `{"code":1,"msg":"tunnel auth not found"}`, true},
		{"500错误", http.StatusInternalServerError, "boom", true},
		{"200空body", http.StatusOK, "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()

			resp, err := visitorHTTPClient.Get(srv.URL)
			if err != nil {
				t.Fatalf("请求失败: %v", err)
			}
			bytes, err := readConfigResponse(resp)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("status=%d body=%q 应报错，却成功", tc.status, tc.body)
				}
				return
			}
			if err != nil {
				t.Fatalf("正常响应不应报错: %v", err)
			}
			if string(bytes) != tc.body {
				t.Fatalf("body 透传不一致: got %q want %q", bytes, tc.body)
			}
		})
	}
}

// TestLoadConfigRejectsEmptyAndError 端到端：loadConfig 对空 body / 非 200 返回错误，
// 不产出零值配置（刷新路径据此保持旧配置）。
func TestLoadConfigRejectsEmptyAndError(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusForbidden} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(status) // 200 时故意空 body
		}))
		tunnel := &Tunnel{}
		_, err := tunnel.loadConfig(srv.URL)
		srv.Close()
		if err == nil {
			t.Fatalf("status=%d 空 body loadConfig 应报错", status)
		}
	}
}