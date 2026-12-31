package queue

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	amqp "github.com/rabbitmq/amqp091-go"
)

type receipt struct {
	action            string
	tag               uint64
	multiple, requeue bool
	err               error
}

func (r *receipt) Ack(tag uint64, multiple bool) error {
	r.action, r.tag, r.multiple = "ack", tag, multiple
	return r.err
}
func (r *receipt) Nack(tag uint64, multiple, requeue bool) error {
	r.action, r.tag, r.multiple, r.requeue = "nack", tag, multiple, requeue
	return r.err
}
func (r *receipt) Reject(tag uint64, requeue bool) error {
	r.action, r.tag, r.requeue = "reject", tag, requeue
	return r.err
}

func TestProcess(t *testing.T) {
	temporary := errors.New("temporary")
	closed := errors.New("closed")
	for _, tc := range []struct {
		handlerErr, brokerErr, want error
		action                      string
		requeue                     bool
	}{
		{nil, nil, nil, "ack", false},
		{nil, closed, closed, "ack", false},
		{fmt.Errorf("bad input: %w", ErrReject), nil, nil, "reject", false},
		{ErrReject, closed, closed, "reject", false},
		{temporary, nil, temporary, "nack", true},
		{temporary, closed, temporary, "nack", true},
	} {
		r := &receipt{err: tc.brokerErr}
		d := amqp.Delivery{Acknowledger: r, DeliveryTag: 7, MessageId: "test", Redelivered: true, Body: []byte("123")}
		err := process(t.Context(), d, func(ctx context.Context, m Message) error {
			if ctx != t.Context() || m.ID != "test" || !m.Redelivered || string(m.Body) != "123" {
				t.Fatal("message metadata mismatch")
			}
			return tc.handlerErr
		})
		if !errors.Is(err, tc.want) || tc.brokerErr != nil && !errors.Is(err, tc.brokerErr) || r.action != tc.action || r.requeue != tc.requeue || r.tag != 7 || r.multiple {
			t.Fatalf("got %+v, err %v, want %+v", r, err, tc)
		}
	}
}

func TestClientValidation(t *testing.T) {
	ctx := t.Context()
	var disabled Client
	if err := disabled.Publish(ctx, "jobs", 1); !errors.Is(err, ErrDisabled) {
		t.Fatal(err)
	}
	handler := func(context.Context, Message) error { t.Fatal("unexpected message"); return nil }
	if err := disabled.Consume(ctx, "jobs", handler); !errors.Is(err, ErrDisabled) {
		t.Fatal(err)
	}
	c := New(new(amqp.Connection))
	for _, name := range []string{"", " ", "amq.test", strings.Repeat("a", 256), "\xff"} {
		if err := c.Publish(ctx, name, 1); !errors.Is(err, ErrInvalidName) {
			t.Fatal(err)
		}
	}
	if err := c.Consume(ctx, "jobs", nil); err == nil {
		t.Fatal("accepted nil handler")
	}
	if err := c.Publish(ctx, "jobs", make(chan int)); err == nil {
		t.Fatal("accepted invalid JSON")
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if err := c.Publish(canceled, "jobs", 1); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if err := c.Consume(canceled, "jobs", handler); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
