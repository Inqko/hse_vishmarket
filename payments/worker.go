package payments

import (
	"context"
	"database/sql"

	"vishmarket/internal/events"
)

func (s Store) Receive(ctx context.Context, e events.Event) error {
	_, err := s.DB.ExecContext(ctx, `
		INSERT INTO inbox(event_id, order_id, user_id, amount)
		VALUES($1, $2, $3, $4)
		ON CONFLICT(event_id) DO NOTHING
	`, e.ID, e.OrderID, e.UserID, e.Amount)
	return err
}

func (s Store) Process(ctx context.Context) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var e events.Event
	err = tx.QueryRowContext(ctx, `
		SELECT event_id, order_id, user_id, amount
		FROM inbox
		WHERE processed_at IS NULL
		ORDER BY received_at
		LIMIT 1
		FOR UPDATE SKIP LOCKED
	`).Scan(&e.ID, &e.OrderID, &e.UserID, &e.Amount)
	if err != nil {
		return err
	}

	result, err := tx.ExecContext(ctx, `
		INSERT INTO payments(order_id, event_id)
		VALUES($1, $2)
		ON CONFLICT(order_id) DO NOTHING
	`, e.OrderID, e.ID)
	if err != nil {
		return err
	}
	inserted, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if inserted == 1 {
		if err = charge(ctx, tx, e); err != nil {
			return err
		}
	}

	_, err = tx.ExecContext(ctx, "UPDATE inbox SET processed_at=now() WHERE event_id=$1", e.ID)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func charge(ctx context.Context, tx *sql.Tx, e events.Event) error {
	result, err := tx.ExecContext(ctx, `
		UPDATE accounts
		SET balance = balance - $1
		WHERE user_id = $2 AND balance >= $1
	`, e.Amount, e.UserID)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	success := n == 1
	if success {
		_, err = tx.ExecContext(ctx, "UPDATE payments SET success=true WHERE order_id=$1", e.OrderID)
		if err != nil {
			return err
		}
	}
	e.Type = events.Completed
	e.Success = &success
	return events.Save(ctx, tx, e)
}
