package broker

import (
	"testing"

	amqp "github.com/rabbitmq/amqp091-go"
)

func TestConfirm(t *testing.T) {
	for _, tc := range []struct {
		name                       string
		ack, returned, wantSuccess bool
	}{
		{"routed", true, false, true},
		{"unrouted", true, true, false},
		{"negative", false, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			confirms := make(chan amqp.Confirmation, 1)
			returns := make(chan amqp.Return, 1)
			if tc.returned {
				returns <- amqp.Return{ReplyText: "NO_ROUTE"}
			}
			confirms <- amqp.Confirmation{Ack: tc.ack}
			err := waitConfirm(t.Context(), "event", confirms, returns)
			if (err == nil) != tc.wantSuccess {
				t.Fatalf("unexpected result: %v", err)
			}
		})
	}
}
