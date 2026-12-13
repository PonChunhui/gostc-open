package bootstrap

import (
	"go.uber.org/zap"
	"gorm.io/gorm"
	"server/global"
	"server/model"
	"server/pkg/orm"
	"server/pkg/orm/mysql"
	"server/pkg/orm/sqlite"
	"server/repository/query"
	"server/service/common/traffic"
)

func InitPersistence() {
	var err error
	switch global.Config.DbType {
	case "mysql", "Mysql":
		global.DB, err = mysql.NewDB(
			mysql.Config{
				Username: global.Config.Mysql.User,
				Password: global.Config.Mysql.Pwd,
				Host:     global.Config.Mysql.Host,
				Port:     global.Config.Mysql.Port,
				Prefix:   global.Config.Mysql.Prefix,
				Extend:   global.Config.Mysql.Extend,
				DbName:   global.Config.Mysql.DB,
			},
			global.Config.Mysql.LogLevel,
			global.BASE_PATH+"/data/sql.log",
			global.MODE == "dev",
		)
	case "sqlite", "Sqlite":
		global.DB, err = sqlite.NewDB(
			global.Config.Sqlite.File,
			global.Config.Sqlite.LogLevel,
			global.BASE_PATH+"/data/sql.log",
			global.MODE == "dev",
		)
	default:
		global.Logger.Fatal("init persistence fail", zap.Any("config", global.Config))
		Release()
	}
	if err != nil {
		global.Logger.Fatal("init persistence fail", zap.Any("config", global.Config), zap.Error(err))
		Release()
	}
	global.Logger.Info("init persistence finish")
	enableDBResolver()
	releaseFunc = append(releaseFunc, func() {
		global.DB.Close()
	})

	if err = autoMigrate(global.DB,
		&model.SystemUser{},
		&model.SystemUserGroup{},
		&model.SystemUserMembership{},
		&model.SystemTrafficPack{},
		&model.SystemTrafficTier{},
		&model.SystemUserQuota{},
		&model.SystemUserEmail{},
		&model.SystemUserPhone{},
		&model.SystemUserCheckin{},
		&model.SystemCdkBatch{},
		&model.SystemCdk{},
		&model.SystemConfig{},
		&model.SystemNotice{},
		&model.SystemAuditLog{},
		&model.GostAuth{},
		&model.GostObs{},
		&model.GostClient{},
		&model.GostClientHost{},
		&model.GostClientHostDomain{},
		&model.GostClientForward{},
		&model.GostClientTunnel{},
		&model.GostClientProxy{},
		&model.GostClientP2P{},
		&model.GostNode{},
		&model.GostNodeBind{},
		&model.GostNodeRule{},
		&model.GostNodeDomain{},
		&model.GostNodePort{},
		&model.GostNodeConfig{},
		&model.GostLoadBalancerGroup{},
		&model.GostTunnelHealth{},
		&model.SystemAlertRule{},
		&model.SystemAlertLog{},
		&model.GostMetric{},
		&model.SystemCert{},
		&model.SystemOrder{},
		&model.SystemBill{},
		&model.SystemPlan{},
		&model.SystemApiToken{},
		&model.SystemTunnelTemplate{},
		&model.SystemClientVersion{},
		&model.SystemReviewConfig{},
		&model.SystemReviewHit{},
	); err != nil {
		global.Logger.Fatal("init table struct fail", zap.Error(err))
		Release()
	}
	global.Logger.Info("init table struct finish")
	cleanupRemovedFrpClientCfg(global.DB.GetDB())
	backfillCdkKind(global.DB.GetDB())
	traffic.SeedDefaults(query.Use(global.DB.GetDB()))
}

// backfillCdkKind 存量卡密批次类型回填（订阅制新增 Kind 列）：
// 有发放组=会员套餐，其余=积分；幂等（仅处理空 Kind）。流量包为新增类型，存量不存在。
func backfillCdkKind(db *gorm.DB) {
	db.Exec("UPDATE system_cdk_batch SET kind = 'group' WHERE kind = '' AND group_code <> ''")
	db.Exec("UPDATE system_cdk_batch SET kind = 'amount' WHERE kind = '' AND (group_code = '' OR group_code IS NULL)")
}

func autoMigrate(db orm.Interface, models ...any) error {
	if err := db.AutoMigrate(models...); err != nil {
		return err
	}
	for _, m := range models {
		db.GetDB().Model(m).Where("version IS NULL").Update("version", 1)
	}
	return nil
}

// cleanupRemovedFrpClientCfg 已移除的「配置隧道」(frp_client_cfg) 功能一次性清理：
// 先删其遗留 GostAuth 授权行（创建时以 TunnelType=HOST 写入、删除隧道时未清理），再 drop 旧表。
// 表名经 NamingStrategy 解析，兼容 mysql 表前缀；sqlite/mysql 通用。幂等：表不存在即跳过。
func cleanupRemovedFrpClientCfg(db *gorm.DB) {
	cfgTable := db.NamingStrategy.TableName("FrpClientCfg")
	if db.Migrator().HasTable(cfgTable) {
		authTable := db.NamingStrategy.TableName("GostAuth")
		if err := db.Exec("DELETE FROM " + authTable + " WHERE tunnel_code IN (SELECT code FROM " + cfgTable + ")").Error; err != nil {
			global.Logger.Error("cleanup config tunnel orphan auth fail", zap.Error(err))
			return
		}
		if err := db.Migrator().DropTable(cfgTable); err != nil {
			global.Logger.Error("drop legacy config tunnel table fail", zap.String("table", cfgTable), zap.Error(err))
			return
		}
		global.Logger.Info("removed legacy config tunnel table", zap.String("table", cfgTable))
	}
	// 残留的功能开关与告警规则（幂等清理，未知 key/事件不再被解析或触发）。
	if err := db.Exec("DELETE FROM "+db.NamingStrategy.TableName("SystemConfig")+" WHERE kind = ? AND key = ?",
		model.SYSTEM_CONFIG_KIND_GOST, "funcCfg").Error; err != nil {
		global.Logger.Error("cleanup funcCfg system config fail", zap.Error(err))
	}
	if err := db.Exec("DELETE FROM "+db.NamingStrategy.TableName("SystemAlertRule")+" WHERE event_type = ?",
		"cfg_apply_failed").Error; err != nil {
		global.Logger.Error("cleanup cfg_apply_failed alert rules fail", zap.Error(err))
	}
}
