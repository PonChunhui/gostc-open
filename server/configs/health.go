package configs

// Health 隧道健康探测配置。
type Health struct {
	Enable          bool `yaml:"enable"`           // 是否启用主动探测
	IntervalSec     int  `yaml:"interval-sec"`     // 探测周期（秒），默认 30
	Concurrency     int  `yaml:"concurrency"`      // 并发探测数，默认 16
	ProbeTimeoutSec int  `yaml:"probe-timeout-sec"`// 单次探测超时（秒），默认 5

	// 一期 FR1 检测加速：arpc 读超时与下发 frpc 的心跳参数。
	ReadTimeoutSec       int `yaml:"read-timeout-sec"`       // arpc 读超时（秒），服务端+客户端，默认 20（原硬编码 50）
	HeartbeatIntervalSec int `yaml:"heartbeat-interval-sec"` // 下发 frpc 心跳间隔（秒），默认 5
	HeartbeatTimeoutSec  int `yaml:"heartbeat-timeout-sec"`  // 下发 frpc 心跳超时（秒），默认 15
}

// ReadTimeoutSecOr 返回 arpc 读超时秒数（默认 20）。
func (h Health) ReadTimeoutSecOr() int {
	if h.ReadTimeoutSec <= 0 {
		return 20
	}
	return h.ReadTimeoutSec
}

// HeartbeatIntervalSecOr 返回下发 frpc 心跳间隔秒数（默认 5）。
func (h Health) HeartbeatIntervalSecOr() int {
	if h.HeartbeatIntervalSec <= 0 {
		return 5
	}
	return h.HeartbeatIntervalSec
}

// HeartbeatTimeoutSecOr 返回下发 frpc 心跳超时秒数（默认 15）。
func (h Health) HeartbeatTimeoutSecOr() int {
	if h.HeartbeatTimeoutSec <= 0 {
		return 15
	}
	return h.HeartbeatTimeoutSec
}
