package config

import (
	"errors"
	"strconv"
	"strings"
	"time"
)

type MySQLConfig struct {
	Enabled         bool
	Host            string
	Port            int
	Username        string
	Password        string
	Database        string
	TLS             bool
	ConnectTimeout  time.Duration
	MaxOpenConns    int
	MaxIdleConns    int
	ConnMaxLifetime time.Duration
}

func defaultMySQL() MySQLConfig {
	return MySQLConfig{
		Host:            "127.0.0.1",
		Port:            3306,
		ConnectTimeout:  5 * time.Second,
		MaxOpenConns:    20,
		MaxIdleConns:    5,
		ConnMaxLifetime: 3 * time.Minute,
	}
}

func (c *MySQLConfig) applyEnv(getenv func(string) string) error {
	overrideEnv(&c.Host, getenv("ADV_MYSQL_HOST"))
	overrideEnv(&c.Username, getenv("ADV_MYSQL_USERNAME"))
	overrideEnv(&c.Password, getenv("ADV_MYSQL_PASSWORD"))
	overrideEnv(&c.Database, getenv("ADV_MYSQL_DATABASE"))
	if value := getenv("ADV_MYSQL_PORT"); value != "" {
		port, err := strconv.Atoi(value)
		if err != nil {
			return errors.New("ADV_MYSQL_PORT 必须是整数")
		}
		c.Port = port
	}
	if value := getenv("ADV_MYSQL_ENABLED"); value != "" {
		enabled, err := strconv.ParseBool(value)
		if err != nil {
			return errors.New("ADV_MYSQL_ENABLED 必须是布尔值")
		}
		c.Enabled = enabled
	}
	return nil
}

func (c MySQLConfig) Validate() error {
	if !c.Enabled {
		return nil
	}
	if strings.TrimSpace(c.Host) == "" || strings.ContainsAny(c.Host, " \t\r\n/@") {
		return errors.New("mysql.host 必须是主机名或 IP 地址")
	}
	if c.Port < 1 || c.Port > 65535 {
		return errors.New("mysql.port 必须在 1 到 65535 之间")
	}
	if strings.TrimSpace(c.Username) == "" || strings.TrimSpace(c.Database) == "" {
		return errors.New("启用 MySQL 时 mysql.username 和 mysql.database 不能为空")
	}
	if c.ConnectTimeout <= 0 || c.ConnMaxLifetime <= 0 {
		return errors.New("mysql.connect_timeout 和 mysql.conn_max_lifetime 必须大于零")
	}
	if c.MaxOpenConns <= 0 || c.MaxIdleConns < 0 || c.MaxIdleConns > c.MaxOpenConns {
		return errors.New("mysql.max_open_conns 必须大于零，mysql.max_idle_conns 必须在 0 和最大连接数之间")
	}
	return nil
}
