// Package cmd 审查器命令行入口（cobra，参照 proxy/cmd）。
// 支持 Pro 习惯的单横线长参数：-s / -code / -listen / -interval（亦兼容 --code 等双横线写法）。
package cmd

import (
	"os"
	"strings"

	"review/bootstrap"
	"review/configs"

	"github.com/spf13/cobra"
)

var (
	flagServer   string
	flagCode     string
	flagListen   string
	flagInterval int
)

// RootCmd 根命令：校验参数后启动审查器。
var RootCmd = &cobra.Command{
	Use:   "review",
	Short: "GOSTC 隧道审查器（host 隧道明文关键字审查，旁路 fail-open）",
	Long: `GOSTC 隧道审查器：接收网关 NDJSON 镜像事件，按面板下发的关键词做大小写不敏感子串匹配，
同 domain+keyword 60s 窗口聚合后上报面板。不落盘任何流量/片段。

用法示例:
  review -s https://panel.example.com -code 配置编号
  review -s https://panel.example.com -code 配置编号 -listen 0.0.0.0:9530 -interval 30`,
	SilenceUsage:  true,
	SilenceErrors: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg := &configs.Config{
			Server:   flagServer,
			Code:     flagCode,
			Listen:   flagListen,
			Interval: flagInterval,
		}
		if err := cfg.Validate(); err != nil {
			return err
		}
		return bootstrap.Run(cfg)
	},
}

func init() {
	RootCmd.Flags().StringVarP(&flagServer, "server", "s", "", "面板地址（必填），如 https://panel.example.com")
	RootCmd.Flags().StringVar(&flagCode, "code", "", "审查配置编号（必填），面板「隧道审查」配置页复制")
	RootCmd.Flags().StringVar(&flagListen, "listen", configs.DefaultListen, "镜像事件 TCP 监听地址")
	RootCmd.Flags().IntVar(&flagInterval, "interval", configs.DefaultInterval, "配置拉取周期（秒）")
}

// Execute 解析参数并执行；错误由 main 打印并非 0 退出。
func Execute() error {
	RootCmd.SetArgs(normalizeArgs(os.Args[1:]))
	return RootCmd.Execute()
}

// normalizeArgs 将单横线长参数（-code/-listen/-interval/-server）改写为 pflag 的双横线形式。
// pflag 原生把 -code 当作短选项簇解析，此处对齐 Pro「-code 配置编号」的使用习惯；
// -s 为注册的短选项，不受影响。
func normalizeArgs(args []string) []string {
	longs := map[string]bool{"code": true, "listen": true, "interval": true, "server": true}
	out := make([]string, 0, len(args))
	for _, a := range args {
		if strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "--") && len(a) > 1 {
			name := a[1:]
			if i := strings.IndexByte(name, '='); i >= 0 {
				name = name[:i]
			}
			if longs[name] {
				a = "-" + a
			}
		}
		out = append(out, a)
	}
	return out
}
