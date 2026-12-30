package bootstrap

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"net"
	"strconv"
	"time"

	mysqldriver "github.com/go-sql-driver/mysql"
	gormmysql "gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"adv/internal/config"
)

func (s *Services) setupDatabase(cfg config.MySQLConfig) error {
	if !cfg.Enabled {
		return nil
	}

	connector, err := newMySQLConnector(cfg)
	if err != nil {
		return fmt.Errorf("初始化 MySQL 驱动失败: %w", err)
	}

	pool := sql.OpenDB(connector)
	pool.SetMaxOpenConns(cfg.MaxOpenConns)
	pool.SetMaxIdleConns(cfg.MaxIdleConns)
	pool.SetConnMaxLifetime(cfg.ConnMaxLifetime)

	db, err := openGORM(pool, cfg.ConnectTimeout)
	if err != nil {
		_ = pool.Close()
		return err
	}
	s.db = db
	s.onClose("关闭数据库异常", pool.Close)
	return nil
}

func newMySQLConnector(cfg config.MySQLConfig) (driver.Connector, error) {
	opts := mysqldriver.NewConfig()
	opts.Net = "tcp"
	opts.Addr = net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))
	opts.Timeout = cfg.ConnectTimeout
	opts.TLSConfig = strconv.FormatBool(cfg.TLS)

	opts.User = cfg.Username
	opts.Passwd = cfg.Password
	opts.DBName = cfg.Database
	opts.ParseTime = true
	opts.Loc = time.Local
	if err := opts.Apply(mysqldriver.Charset("utf8mb4", "")); err != nil {
		return nil, err
	}
	return mysqldriver.NewConnector(opts)
}

func openGORM(pool *sql.DB, timeout time.Duration) (*gorm.DB, error) {
	// 启动时只做一次带超时的连接检查，跳过 GORM 的版本查询和自动 Ping。
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	if err := pool.PingContext(ctx); err != nil {
		return nil, fmt.Errorf("连接 MySQL 失败: %w", err)
	}

	dialect := gormmysql.New(gormmysql.Config{
		Conn:                      pool,
		SkipInitializeWithVersion: true,
	})
	db, err := gorm.Open(dialect, &gorm.Config{
		DisableAutomaticPing: true,
		Logger:               logger.Discard,
	})
	if err != nil {
		return nil, fmt.Errorf("初始化 GORM 失败: %w", err)
	}
	return db, nil
}
