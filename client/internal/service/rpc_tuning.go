package service

import (
	"time"

	"gostc-sub/pkg/env"
)

// A6：控制面 keepalive / 读超时由硬编码改为可经环境变量覆盖，默认保持 15s/20s 不变，
// 与服务端 ReadTimeoutSecOr() 默认值对齐。弱网环境可放宽客户端读超时（GOSTC_RPC_READ_TIMEOUT_SEC），
// 无需改代码。服务端 reg 下发建议值为后续增强，此处先提供本地覆盖能力。
var (
	rpcKeepalive   = time.Duration(env.GetEnv("GOSTC_RPC_KEEPALIVE_SEC", 15)) * time.Second
	rpcReadTimeout = time.Duration(env.GetEnv("GOSTC_RPC_READ_TIMEOUT_SEC", 20)) * time.Second
)