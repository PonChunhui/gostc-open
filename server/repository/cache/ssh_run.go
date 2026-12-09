package cache

import (
	"time"

	"server/global"
)

// G：SSH 隧道网关虚拟客户端会话映射。
// SSH 模式没有客户端级 metas，NewUserConn/NewWorkConn 插件无法从 User.Metas
// 取得隧道凭据。NewProxy 通过完整凭据校验（--metadatas + 命名前缀 + 过期/配额）
// 后记录 runId→tunnelCode，供后续钩子回退鉴权。
// runId 由 frps 随机分配，用户不可见也不可伪造；映射仅在凭据校验通过后写入。
const ssh_run_key = "frp:ssh:run:"

// sshRunTTL 会话映射有效期；同一会话重新注册代理（NewProxy）时刷新。
const sshRunTTL = 24 * time.Hour

func SetSshRunTunnel(runId, tunnelCode string) {
	if runId == "" || tunnelCode == "" {
		return
	}
	global.Cache.SetString(ssh_run_key+runId, tunnelCode, sshRunTTL)
}

func GetSshRunTunnel(runId string) string {
	if runId == "" {
		return ""
	}
	return global.Cache.GetString(ssh_run_key + runId)
}

func DelSshRunTunnel(runId string) {
	global.Cache.Del(ssh_run_key + runId)
}
