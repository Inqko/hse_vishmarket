package events

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"regexp"
)

const (
	Requested = "PaymentRequested"
	Completed = "PaymentCompleted"
)

var ValidID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,128}$`)

type Event struct {
	ID      string `json:"event_id"`
	Type    string `json:"type"`
	OrderID int64  `json:"order_id"`
	UserID  string `json:"user_id"`
	Amount  int64  `json:"amount"`
	Success *bool  `json:"success,omitempty"`
}

func (e Event) Valid(kind string) bool {
	return e.Type == kind && ValidID.MatchString(e.ID) && ValidID.MatchString(e.UserID) &&
		e.OrderID > 0 && e.Amount > 0 && (e.Success != nil) == (kind == Completed)
}

func Save(ctx context.Context, tx *sql.Tx, e Event) error {
	e.ID = rand.Text()
	body, err := json.Marshal(e)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO outbox(event_id,body) VALUES($1,$2)", e.ID, string(body))
	return err
}
