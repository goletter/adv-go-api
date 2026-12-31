// Package queue publishes and consumes JSON messages on durable RabbitMQ queues.
package queue

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	amqp "github.com/rabbitmq/amqp091-go"
)

var (
	ErrDisabled    = errors.New("queue: RabbitMQ is disabled")
	ErrInvalidName = errors.New("queue: invalid queue name")
	ErrUnconfirmed = errors.New("queue: publish was not confirmed")
	// ErrReject rejects a permanent failure without requeueing and continues consuming.
	ErrReject = errors.New("queue: reject message")
)

// Client shares a caller-owned connection. Each call uses its own channel.
type Client struct{ conn *amqp.Connection }

func New(conn *amqp.Connection) Client { return Client{conn: conn} }

func (c Client) validate(ctx context.Context, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if c.conn == nil {
		return ErrDisabled
	}
	return ValidateName(name)
}

// ValidateName checks a queue name without opening a connection.
func ValidateName(name string) error {
	if strings.TrimSpace(name) == "" || len(name) > 255 || !utf8.ValidString(name) || strings.HasPrefix(name, "amq.") {
		return ErrInvalidName
	}
	return nil
}

func (c Client) channel(name string) (*amqp.Channel, error) {
	ch, err := c.conn.Channel()
	if err != nil {
		return nil, fmt.Errorf("queue: open channel: %w", err)
	}
	if _, err := ch.QueueDeclare(name, true, false, false, false, nil); err != nil {
		_ = ch.Close()
		return nil, fmt.Errorf("queue: declare %q: %w", name, err)
	}
	return ch, nil
}

// Publish sends a persistent JSON message via the default exchange.
// A timeout while waiting for confirmation leaves the outcome unknown.
func (c Client) Publish(ctx context.Context, name string, value any) error {
	if err := c.validate(ctx, name); err != nil {
		return err
	}
	body, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("queue: encode message: %w", err)
	}
	ch, err := c.channel(name)
	if err != nil {
		return err
	}
	defer ch.Close()
	if err := ch.Confirm(false); err != nil {
		return fmt.Errorf("queue: enable confirms: %w", err)
	}
	returned := ch.NotifyReturn(make(chan amqp.Return, 1))
	confirmation, err := ch.PublishWithDeferredConfirmWithContext(ctx, "", name, true, false, amqp.Publishing{
		ContentType: "application/json", DeliveryMode: amqp.Persistent,
		MessageId: rand.Text(), Timestamp: time.Now(), Body: body,
	})
	if err != nil {
		return fmt.Errorf("queue: publish %q: %w", name, err)
	}
	if confirmation == nil {
		return ErrUnconfirmed
	}
	ok, err := confirmation.WaitContext(ctx)
	if err != nil {
		return fmt.Errorf("queue: confirm %q: %w", name, err)
	}
	if !ok {
		return ErrUnconfirmed
	}
	// RabbitMQ returns an unroutable mandatory message before confirming it.
	select {
	case ret, open := <-returned:
		if open {
			return fmt.Errorf("queue: returned %q: %d %s", name, ret.ReplyCode, ret.ReplyText)
		}
	default:
	}
	return nil
}

// Message omits the AMQP acknowledger because Consume settles each delivery.
type Message struct {
	ID          string
	Body        json.RawMessage
	Redelivered bool
}

type Handler func(context.Context, Message) error

// Consume processes one message at a time until cancellation or failure.
// A nil result acknowledges the message. ErrReject discards or dead-letters it.
// Other errors requeue the message and stop this consumer to avoid a tight retry loop.
func (c Client) Consume(ctx context.Context, name string, handle Handler) error {
	if err := c.validate(ctx, name); err != nil {
		return err
	}
	if handle == nil {
		return errors.New("queue: handler is required")
	}
	ch, err := c.channel(name)
	if err != nil {
		return err
	}
	defer ch.Close()
	if err := ch.Qos(1, 0, false); err != nil {
		return fmt.Errorf("queue: set prefetch: %w", err)
	}
	deliveries, err := ch.ConsumeWithContext(ctx, name, "", false, false, false, false, nil)
	if err != nil {
		return fmt.Errorf("queue: consume %q: %w", name, err)
	}
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case d, open := <-deliveries:
			if err := ctx.Err(); err != nil {
				return err
			}
			if !open {
				return fmt.Errorf("queue: consumer for %q stopped: %w", name, amqp.ErrClosed)
			}
			if err := process(ctx, d, handle); err != nil {
				return fmt.Errorf("queue: consume %q: %w", name, err)
			}
		}
	}
}

func process(ctx context.Context, d amqp.Delivery, handle Handler) error {
	err := handle(ctx, Message{ID: d.MessageId, Body: d.Body, Redelivered: d.Redelivered})
	switch {
	case err == nil:
		return d.Ack(false)
	case errors.Is(err, ErrReject):
		return d.Reject(false)
	default:
		return errors.Join(err, d.Nack(false, true))
	}
}
