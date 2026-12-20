package orders

import (
	"context"
	"database/sql"

	"vishmarket/internal/events"
)

type Store struct{ DB *sql.DB }

type Order struct {
	ID          int64  `json:"id"`
	UserID      string `json:"user_id"`
	Amount      int64  `json:"amount"`
	Description string `json:"description"`
	Status      string `json:"status"`
}

func (s Store) Create(ctx context.Context, user string, amount int64, description string) (Order, error) {
	o := Order{UserID: user, Amount: amount, Description: description}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return o, err
	}
	defer tx.Rollback()
	err = tx.QueryRowContext(ctx, `
		INSERT INTO orders(user_id, amount, description)
		VALUES($1, $2, $3)
		RETURNING id, status
	`, user, amount, description).Scan(&o.ID, &o.Status)
	if err != nil {
		return o, err
	}
	err = events.Save(ctx, tx, events.Event{Type: events.Requested, OrderID: o.ID, UserID: user, Amount: amount})
	if err != nil {
		return o, err
	}
	return o, tx.Commit()
}

func (s Store) Complete(ctx context.Context, e events.Event) error {
	status := "CANCELLED"
	if *e.Success {
		status = "FINISHED"
	}
	_, err := s.DB.ExecContext(ctx, `
		UPDATE orders
		SET status = $1, result_event_id = $2
		WHERE id = $3 AND user_id = $4 AND amount = $5 AND status = 'NEW'
	`, status, e.ID, e.OrderID, e.UserID, e.Amount)
	return err
}

func (s Store) Get(ctx context.Context, user string, id int64) (Order, error) {
	o := Order{ID: id, UserID: user}
	err := s.DB.QueryRowContext(ctx, "SELECT amount,description,status FROM orders WHERE user_id=$1 AND id=$2", user, id).Scan(&o.Amount, &o.Description, &o.Status)
	return o, err
}

func (s Store) List(ctx context.Context, user string) ([]Order, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT id, amount, description, status
		FROM orders
		WHERE user_id = $1
		ORDER BY id DESC
	`, user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Order{}
	for rows.Next() {
		o := Order{UserID: user}
		if err = rows.Scan(&o.ID, &o.Amount, &o.Description, &o.Status); err != nil {
			return nil, err
		}
		list = append(list, o)
	}
	return list, rows.Err()
}
