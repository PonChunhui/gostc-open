package main

// 演示舰队模拟器：通过 arpc(WebSocket) 注册演示节点/客户端并持续心跳，
// 上报节点负载与隧道流量，让后台仪表盘/列表页呈现"活的"运营数据。
// 用法: 在 server 目录下 go run ./cmd/demofleet [-addr 127.0.0.1:8080]
// 需先运行 seeder 注入演示数据，且 server 已启动。停止本程序后节点/客户端会转为离线。

import (
	"flag"
	"fmt"
	"math/rand"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/lesismal/arpc"
	"github.com/lesismal/arpc/codec"
	"gopkg.in/yaml.v3"
	"gorm.io/gorm"
	"server/pkg/rpc_protocol/websocket"
)

const demoVersion = "v2.0.14-rc1"

// 与 server/client 一致：arpc 全局使用 YAML codec（结构体字段名为小写）
type yamlCodec struct{}

func (yamlCodec) Marshal(v interface{}) ([]byte, error)   { return yaml.Marshal(v) }
func (yamlCodec) Unmarshal(data []byte, v interface{}) error { return yaml.Unmarshal(data, v) }

type entity struct {
	Code string
	Key  string
	Name string
	Os   string // 客户端用
}

func main() {
	codec.SetCodec(yamlCodec{})
	addr := flag.String("addr", "127.0.0.1:8080", "server address")
	dbPath := flag.String("db", "data/data.db", "sqlite path")
	flag.Parse()

	db, err := gorm.Open(sqlite.Open("file:"+*dbPath+"?mode=ro"), &gorm.Config{})
	if err != nil {
		fmt.Println("open db fail:", err)
		os.Exit(1)
	}

	var nodes, clients []entity
	var tunnelCodes []string
	db.Table("gost_node").Select("code, key, name").Order("id").Limit(3).Scan(&nodes)
	db.Table("gost_client").Select("code, key, name").Order("id").Limit(3).Scan(&clients)
	clientOs := []string{"windows", "darwin", "linux"}
	for i := range clients {
		clients[i].Os = clientOs[i%len(clientOs)]
	}
	for _, t := range []string{"gost_client_host", "gost_client_forward", "gost_client_tunnel", "gost_client_proxy", "gost_client_p2_p"} {
		var codes []string
		db.Table(t).Select("code").Scan(&codes)
		tunnelCodes = append(tunnelCodes, codes...)
	}
	if len(nodes) == 0 || len(clients) == 0 {
		fmt.Println("no demo entities found, run seeder first")
		os.Exit(1)
	}
	fmt.Printf("fleet: nodes=%d clients=%d tunnels=%d -> %s\n", len(nodes), len(clients), len(tunnelCodes), *addr)

	wsURL := "ws://" + *addr + "/rpc/ws"
	rnd := rand.New(rand.NewSource(time.Now().UnixNano()))
	var mu sync.Mutex
	trafficConn := func() *arpc.Client { return nil }

	// 节点连接：注册 + 心跳 + 负载上报
	for _, n := range nodes {
		n := n
		go maintain(wsURL, func(c *arpc.Client) error {
			var reply string
			if err := c.Call("rpc/node/reg", map[string]string{
				"key": n.Key, "version": demoVersion, "domain": "1", "domain_cache": "1",
			}, &reply, time.Second*5); err != nil {
				return err
			}
			if reply != "success" {
				return fmt.Errorf("node reg: %s", reply)
			}
			fmt.Println("node registered:", n.Name)
			mu.Lock()
			tc := c
			trafficConn = func() *arpc.Client { return tc }
			mu.Unlock()
			for {
				time.Sleep(time.Second * 15)
				var r string
				if err := c.Call("rpc/node/ping", "", &r, time.Second*5); err != nil {
					return err
				}
				load := map[string]int64{
					"clientcount":     int64(2 + rnd.Intn(6)),
					"tunnelcount":     int64(3 + rnd.Intn(10)),
					"connectioncount": int64(40 + rnd.Intn(200)),
				}
				if err := c.Call("rpc/node/load", load, &r, time.Second*5); err != nil {
					return err
				}
			}
		})
	}

	// 客户端连接：注册 + 心跳
	for _, cl := range clients {
		cl := cl
		go maintain(wsURL, func(c *arpc.Client) error {
			var reply string
			if err := c.Call("rpc/client/reg", map[string]string{
				"key": cl.Key, "version": demoVersion, "os": cl.Os,
			}, &reply, time.Second*5); err != nil {
				return err
			}
			if reply != "success" {
				return fmt.Errorf("client reg: %s", reply)
			}
			fmt.Println("client registered:", cl.Name, "("+cl.Os+")")
			for {
				time.Sleep(time.Second * 15)
				var r string
				if err := c.Call("rpc/client/ping", "", &r, time.Second*5); err != nil {
					return err
				}
			}
		})
	}

	// 流量上报：启动先灌一批今日流量，随后持续小步增长
	go func() {
		time.Sleep(time.Second * 5)
		burst := true
		for {
			mu.Lock()
			c := trafficConn()
			mu.Unlock()
			if c == nil {
				time.Sleep(time.Second * 3)
				continue
			}
			for _, code := range tunnelCodes {
				var in, out int64
				if burst {
					in = int64(100+rnd.Intn(300)) * 1024 * 1024
					out = int64(80+rnd.Intn(220)) * 1024 * 1024
				} else {
					in = int64(1+rnd.Intn(8)) * 1024 * 1024
					out = int64(1+rnd.Intn(6)) * 1024 * 1024
				}
				var r string
				if err := c.Call("rpc/metrics/input", map[string]any{
					"name": code + "_tcp", "proxytype": "tcp", "total": in,
				}, &r, time.Second*5); err != nil {
					fmt.Println("metrics input call err:", err)
					break
				}
				if r != "success" {
					fmt.Println("metrics input reply:", r, "tunnel:", code)
				}
				_ = c.Call("rpc/metrics/output", map[string]any{
					"name": code + "_tcp", "proxytype": "tcp", "total": out,
				}, &r, time.Second*5)
			}
			if burst {
				fmt.Println("initial traffic burst done")
				burst = false
			}
			time.Sleep(time.Second * 10)
		}
	}()

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	<-sig
	fmt.Println("fleet stopped")
}

// maintain 维持一条 arpc 连接，断开后自动重连
func maintain(wsURL string, run func(c *arpc.Client) error) {
	for {
		c, err := arpc.NewClient(func() (net.Conn, error) {
			return websocket.Dial(wsURL, http.Header{})
		})
		if err != nil {
			time.Sleep(time.Second * 3)
			continue
		}
		err = run(c)
		c.Stop()
		if err != nil {
			fmt.Println("connection lost:", err, "-> reconnect in 3s")
		}
		time.Sleep(time.Second * 3)
	}
}
