package engine

import (
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"time"
)

// C3：UpdateTag 由秒级（time.DateTime）改为 UnixNano 单调分量。
//
// 背景：原 tag = updatedAt.Format(time.DateTime)（秒级），同秒两次更新 tag 相同 →
// 客户端 checkUpdate「只比不等」会拒绝第二次（B4）；异步乱序下迟到的旧推送也可能覆盖新配置。
//
// 方案：用 updatedAt.UnixNano() 派生 tag（SQLite/gormlite 回读保留亚秒精度，已验证），
// 同一配置版本 tag 稳定（重推幂等、对账不漂移），不同版本（哪怕同秒）tag 单调递增。
// 保持字符串形态：旧客户端「只比不等」逻辑对新 tag 照常工作（不同即应用），向后兼容。
// 推送路径与期望态对账（expected.go）使用完全相同的公式，保证 C2 比对一致。
//
// 注：MySQL 后端若 DATETIME 为秒精度，同秒双更新仍可能同 tag（罕见边界，主部署为 SQLite）。

// tunnelTag 隧道类（host/forward/tunnel/proxy/p2p）tag：隧道版本#节点版本。
func tunnelTag(updatedAt, nodeUpdatedAt time.Time) string {
	return strconv.FormatInt(updatedAt.UnixNano(), 10) + "#" + strconv.FormatInt(nodeUpdatedAt.UnixNano(), 10)
}

// singleTag 单记录类（node）tag。
func singleTag(updatedAt time.Time) string {
	return strconv.FormatInt(updatedAt.UnixNano(), 10)
}

// nodeConfigTag 节点frps配置tag：节点版本#自定义404内容指纹。
// 404内容变化（含启用/禁用）→ tag变化 → 节点重新应用；内容稳定 → 对账重推幂等跳过。
// 客户端 checkUpdate「只比不等」，哈希后缀不影响其语义；tunnelTag 不含该分量，不会引发隧道全量重推。
func nodeConfigTag(updatedAt time.Time, custom404 string) string {
	sum := sha256.Sum256([]byte(custom404))
	return singleTag(updatedAt) + "#" + hex.EncodeToString(sum[:4])
}
