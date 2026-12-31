package bootstrap

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"strconv"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"adv/internal/config"
	"adv/pkg/queue"
)

func (s *Services) setupRabbitMQ(cfg config.RabbitMQConfig) error {
	if !cfg.Enabled {
		return nil
	}
	conn, err := DialRabbitMQ(cfg)
	if err != nil {
		return err
	}
	s.rabbitMQ = conn
	s.queue = queue.New(conn)
	s.onClose("关闭 RabbitMQ 异常", func() error {
		err := conn.CloseDeadline(time.Now().Add(cfg.ConnectTimeout))
		if errors.Is(err, amqp.ErrClosed) {
			return nil
		}
		return err
	})
	return nil
}

// DialRabbitMQ 为独立程序建立连接，调用方负责关闭。仅在启用 RabbitMQ 时连接。
func DialRabbitMQ(cfg config.RabbitMQConfig) (*amqp.Connection, error) {
	if !cfg.Enabled {
		return nil, queue.ErrDisabled
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	// 认证信息和虚拟主机单独传递，避免凭据进入连接地址及其错误日志。
	scheme := "amqp"
	opts := amqp.Config{
		SASL:     []amqp.Authentication{&amqp.PlainAuth{Username: cfg.Username, Password: cfg.Password}},
		Vhost:    cfg.VHost,
		Dial:     amqp.DefaultDial(cfg.ConnectTimeout),
		Recovery: &amqp.Recovery{},
	}
	if cfg.TLS {
		scheme = "amqps"
		opts.TLSClientConfig = &tls.Config{ServerName: cfg.Host, MinVersion: tls.VersionTLS12}
	}
	address := scheme + "://" + net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))
	conn, err := amqp.DialConfig(address, opts)
	if err != nil {
		return nil, fmt.Errorf("连接 RabbitMQ 失败: %w", err)
	}
	return conn, nil
}
