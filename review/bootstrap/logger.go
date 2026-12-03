package bootstrap

import (
	"os"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// newLogger 控制台 zap 日志（对齐 proxy 的 zap 用法，级别默认 info）。
// 审查器不写任何日志文件：隐私最小化，磁盘零流量留存（PRD §2 硬约束 2）。
// 日志内容仅 domain/keyword/计数等元数据，绝不输出 snippet 全文。
func newLogger() *zap.Logger {
	encCfg := zap.NewProductionEncoderConfig()
	encCfg.EncodeTime = zapcore.TimeEncoderOfLayout("2006-01-02 15:04:05.000")
	encCfg.EncodeLevel = zapcore.CapitalLevelEncoder
	core := zapcore.NewCore(
		zapcore.NewConsoleEncoder(encCfg),
		zapcore.Lock(os.Stdout),
		zap.InfoLevel,
	)
	return zap.New(core, zap.AddCaller())
}
