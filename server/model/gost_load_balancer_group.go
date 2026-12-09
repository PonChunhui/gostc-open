package model

// 负载均衡组类型：与 frp 代理类型对应。tcp 用于端口转发，http/https 用于域名解析。
const (
	GOST_LB_TYPE_TCP   = "tcp"
	GOST_LB_TYPE_HTTP  = "http"
	GOST_LB_TYPE_HTTPS = "https"
)

// GostLoadBalancerGroup 平台托管的负载均衡组。
// frp 组名使用本实体的 Code（UUID，全局唯一），Name 仅作展示；
// GroupKey 由平台自动生成并保管，成员隧道通过 LoadBalancerGroupCode 关联，
// 引擎据此注入 v1.LoadBalancerConfig{Group:Code, GroupKey}。
// tcp 组的共享远程端口由组拥有（一条 GostNodePort），成员隧道复用、不单独分配。
type GostLoadBalancerGroup struct {
	Base
	Name      string   `gorm:"column:name;size:64;comment:组展示名"`
	NodeCode  string   `gorm:"column:node_code;index;size:100;comment:节点编号"`
	Node      GostNode `gorm:"foreignKey:NodeCode;references:Code"`
	Type      string   `gorm:"column:type;size:10;comment:类型tcp/http/https"`
	Port      string   `gorm:"column:port;size:10;comment:tcp共享远程端口"`
	Domain    string   `gorm:"column:domain;size:255;comment:http/https共享域名"`
	Locations string   `gorm:"column:locations;size:1000;comment:http/https路径JSON"`
	GroupKey  string   `gorm:"column:group_key;size:64;comment:组密钥"`
	UserCode  string   `gorm:"column:user_code;index;size:100;comment:用户编号"`
	Enable    int      `gorm:"column:enable;size:1;default:1;comment:启用状态"`
	Remark    string   `gorm:"column:remark;size:255;comment:备注"`
}

func (g *GostLoadBalancerGroup) GetLocations() []string {
	return parseStringList(g.Locations)
}

func (g *GostLoadBalancerGroup) SetLocations(locations []string) {
	g.Locations = MarshalStringList(locations)
}
