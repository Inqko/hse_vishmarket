package payments

import (
	"context"
	"database/sql"
	"errors"

	"github.com/lib/pq"
)

type Store struct{ DB *sql.DB }

var ErrOverflow = errors.New("balance limit exceeded")

func (s Store) Create(ctx context.Context, user string) (int64, error) {
	var balance int64
	err := s.DB.QueryRowContext(ctx, `
		INSERT INTO accounts(user_id)
		VALUES($1)
		ON CONFLICT DO NOTHING
		RETURNING balance
	`, user).Scan(&balance)
	return balance, err
}

func (s Store) Balance(ctx context.Context, user string) (int64, error) {
	var balance int64
	err := s.DB.QueryRowContext(ctx, "SELECT balance FROM accounts WHERE user_id=$1", user).Scan(&balance)
	return balance, err
}

func (s Store) TopUp(ctx context.Context, user string, amount int64) (int64, error) {
	var balance int64
	err := s.DB.QueryRowContext(ctx, `
		UPDATE accounts
		SET balance = balance + $1
		WHERE user_id = $2 AND $1::bigint > 0
		RETURNING balance
	`, amount, user).Scan(&balance)
	var dbErr *pq.Error
	if errors.As(err, &dbErr) && dbErr.Code == "22003" {
		return 0, ErrOverflow
	}
	return balance, err
}
