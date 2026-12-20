package integration

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"vishmarket/internal/broker"
	"vishmarket/internal/events"
	"vishmarket/payments"
)

func start(t *testing.T, url, queue string, work func(context.Context, *amqp.Channel) error) func() {
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		broker.Run(ctx, url, queue, func(ch *amqp.Channel) error { return work(ctx, ch) })
	}()
	stop := func() { cancel(); <-done }
	t.Cleanup(stop)
	return stop
}

func TestBrokerRecovery(t *testing.T) {
	url := os.Getenv("TEST_AMQP_URL")
	if url == "" {
		t.Skip("requires isolated RabbitMQ")
	}
	o, p := stores(t)
	user := account(t, p, 100)
	ctx := t.Context()
	order, err := o.Create(ctx, user, 40, "coffee")
	check(t, err)
	e := event(t, o.DB, order.ID)

	conn, err := amqp.Dial(url)
	check(t, err)
	defer conn.Close()
	ch, err := conn.Channel()
	check(t, err)
	timeout, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	err = broker.Publish(timeout, o.DB, ch, rand.Text())
	if err == nil || !strings.Contains(err.Error(), "unrouted") {
		t.Fatalf("expected mandatory return: %v", err)
	}
	var pending bool
	check(t, o.DB.QueryRow("SELECT published_at IS NULL FROM outbox WHERE event_id=$1", e.ID).Scan(&pending))
	if !pending {
		t.Fatal("unrouted event marked published")
	}

	saved := make(chan struct{}, 1)
	stopConsumer := start(t, url, events.Requested, func(ctx context.Context, ch *amqp.Channel) error {
		return broker.Consume(ctx, ch, events.Requested, func(ctx context.Context, e events.Event) error {
			if err := p.Receive(ctx, e); err != nil {
				return err
			}
			saved <- struct{}{}
			return errors.New("stop before ack")
		})
	})
	publish := func(ctx context.Context, ch *amqp.Channel) error {
		return broker.Publish(ctx, o.DB, ch, events.Requested)
	}
	stopPublisher := start(t, url, events.Requested, publish)
	select {
	case <-saved:
	case <-time.After(10 * time.Second):
		t.Fatal("inbox not saved")
	}
	stopConsumer()
	stopPublisher()
	check(t, p.DB.Close())
	p = payments.Store{DB: database(t, "TEST_PAYMENTS_URL")}
	check(t, p.Process(ctx))
	balance(t, p, user, 60)

	received := make(chan string, 3)
	start(t, url, events.Requested, func(ctx context.Context, ch *amqp.Channel) error {
		return broker.Consume(ctx, ch, events.Requested, func(ctx context.Context, e events.Event) error {
			if err := p.Receive(ctx, e); err != nil {
				return err
			}
			received <- e.ID
			return nil
		})
	})
	_, err = o.DB.Exec("UPDATE outbox SET published_at=NULL WHERE event_id=$1", e.ID)
	check(t, err)
	start(t, url, events.Requested, publish)
	for range 2 {
		select {
		case id := <-received:
			if id != e.ID {
				t.Fatal(id)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("expected redelivery and republication")
		}
	}
	start(t, url, events.Completed, func(ctx context.Context, ch *amqp.Channel) error {
		return broker.Publish(ctx, p.DB, ch, events.Completed)
	})
	start(t, url, events.Completed, func(ctx context.Context, ch *amqp.Channel) error {
		return broker.Consume(ctx, ch, events.Completed, o.Complete)
	})
	waitFor(t, func() bool {
		got, err := o.Get(ctx, user, order.ID)
		return err == nil && got.Status == "FINISHED"
	})
	balance(t, p, user, 60)
}
