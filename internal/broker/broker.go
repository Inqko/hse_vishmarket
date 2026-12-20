package broker

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"vishmarket/internal/events"
)

type Handler func(context.Context, events.Event) error

func Run(ctx context.Context, url, queue string, work func(*amqp.Channel) error) {
	for ctx.Err() == nil {
		err := session(ctx, url, queue, work)
		if ctx.Err() != nil {
			return
		}
		log.Printf("%s: %v, reconnecting", queue, err)
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}

func session(ctx context.Context, url, queue string, work func(*amqp.Channel) error) error {
	var dialer net.Dialer
	dialer.Timeout = 5 * time.Second
	var socket net.Conn
	var stop func() bool
	conn, err := amqp.DialConfig(url, amqp.Config{Heartbeat: 5 * time.Second, Dial: func(network, address string) (net.Conn, error) {
		var err error
		socket, err = dialer.DialContext(ctx, network, address)
		if err != nil {
			return nil, err
		}
		stop = context.AfterFunc(ctx, func() { socket.Close() })
		return socket, socket.SetDeadline(time.Now().Add(10 * time.Second))
	}})
	if socket != nil {
		defer socket.Close()
		defer stop()
	}
	if err != nil {
		return err
	}
	defer func() { conn.CloseDeadline(time.Now().Add(time.Second)) }()
	ch, err := conn.Channel()
	if err != nil {
		return err
	}
	if _, err = ch.QueueDeclare(queue, true, false, false, false, nil); err != nil {
		return err
	}
	return work(ch)
}

func Consume(ctx context.Context, ch *amqp.Channel, queue string, handle Handler) error {
	if err := ch.Qos(1, 0, false); err != nil {
		return err
	}
	deliveries, err := ch.Consume(queue, "", false, false, false, false, nil)
	if err != nil {
		return err
	}
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case d, ok := <-deliveries:
			if !ok {
				return amqp.ErrClosed
			}
			var e events.Event
			if json.Unmarshal(d.Body, &e) != nil || !e.Valid(queue) {
				log.Printf("reject invalid message in %s", queue)
				if err = d.Reject(false); err != nil {
					return err
				}
				continue
			}
			if err = handle(ctx, e); err != nil {
				return err
			}
			if err = d.Ack(false); err != nil {
				return err
			}
		}
	}
}

func Publish(ctx context.Context, db *sql.DB, ch *amqp.Channel, queue string) error {
	if err := ch.Confirm(false); err != nil {
		return err
	}
	confirms := ch.NotifyPublish(make(chan amqp.Confirmation, 1))
	returns := ch.NotifyReturn(make(chan amqp.Return, 1))
	closed := ch.NotifyClose(make(chan *amqp.Error, 1))
	send := func(id string, body []byte) error {
		msg := amqp.Publishing{MessageId: id, ContentType: "application/json", DeliveryMode: amqp.Persistent, Body: body}
		if err := ch.PublishWithContext(ctx, "", queue, true, false, msg); err != nil {
			return err
		}
		return waitConfirm(ctx, id, confirms, returns)
	}

	for {
		err := publishNext(ctx, db, send)
		if errors.Is(err, sql.ErrNoRows) {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-closed:
				return amqp.ErrClosed
			case <-time.After(150 * time.Millisecond):
			}
		} else if err != nil {
			return err
		}
	}
}

func waitConfirm(ctx context.Context, id string, confirms <-chan amqp.Confirmation, returns <-chan amqp.Return) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(10 * time.Second):
		return errors.New("publisher confirm timeout")
	case confirm, ok := <-confirms:
		if !ok || !confirm.Ack {
			return errors.New("publish not confirmed")
		}
		select {
		case ret := <-returns:
			return fmt.Errorf("unrouted message %s: %s", id, ret.ReplyText)
		default:
			return nil
		}
	}
}

func publishNext(ctx context.Context, db *sql.DB, send func(string, []byte) error) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var id string
	var body []byte
	err = tx.QueryRowContext(ctx, `
		SELECT event_id, body
		FROM outbox
		WHERE published_at IS NULL
		ORDER BY created_at
		LIMIT 1
		FOR UPDATE SKIP LOCKED
	`).Scan(&id, &body)
	if err != nil {
		return err
	}
	if err = send(id, body); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "UPDATE outbox SET published_at=now() WHERE event_id=$1", id)
	if err != nil {
		return err
	}
	return tx.Commit()
}
