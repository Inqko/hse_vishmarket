package integration

import (
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"sync"
	"testing"
	"time"

	"vishmarket/internal/events"
	"vishmarket/orders"
	"vishmarket/payments"
)

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func database(t *testing.T, key string) *sql.DB {
	t.Helper()
	url := os.Getenv(key)
	if url == "" {
		t.Skip("requires isolated test databases")
	}
	db, err := sql.Open("postgres", url)
	check(t, err)
	t.Cleanup(func() { db.Close() })
	check(t, db.Ping())
	return db
}

func stores(t *testing.T) (orders.Store, payments.Store) {
	o := orders.Store{DB: database(t, "TEST_ORDERS_URL")}
	p := payments.Store{DB: database(t, "TEST_PAYMENTS_URL")}
	for _, db := range []*sql.DB{o.DB, p.DB} {
		var name string
		check(t, db.QueryRow("SELECT current_database()").Scan(&name))
		if name != "payments" && name != "orders" {
			t.Fatal("unexpected test database")
		}
	}
	return o, p
}

func account(t *testing.T, p payments.Store, amount int64) string {
	user := rand.Text()
	balance, err := p.Create(t.Context(), user)
	check(t, err)
	if balance != 0 {
		t.Fatal(balance)
	}
	_, err = p.TopUp(t.Context(), user, amount)
	check(t, err)
	return user
}

func balance(t *testing.T, p payments.Store, user string, want int64) {
	t.Helper()
	got, err := p.Balance(t.Context(), user)
	check(t, err)
	if got != want {
		t.Fatalf("balance=%d want %d", got, want)
	}
}

func event(t *testing.T, db *sql.DB, id int64) events.Event {
	var body []byte
	check(t, db.QueryRow("SELECT body FROM outbox WHERE (body->>'order_id')::bigint=$1", id).Scan(&body))
	var e events.Event
	check(t, json.Unmarshal(body, &e))
	return e
}

func TestPayment(t *testing.T) {
	o, p := stores(t)
	ctx := t.Context()
	for _, tc := range []struct {
		initial int64
		status  string
		left    int64
	}{
		{100, "FINISHED", 0}, {99, "CANCELLED", 99}, {0, "CANCELLED", 0},
	} {
		user := rand.Text()
		if tc.initial > 0 {
			user = account(t, p, tc.initial)
		}
		order, err := o.Create(ctx, user, 100, "book")
		check(t, err)
		if order.Status != "NEW" {
			t.Fatal(order)
		}
		e := event(t, o.DB, order.ID)
		check(t, p.Receive(ctx, e))
		check(t, p.Receive(ctx, e))
		check(t, p.Process(ctx))
		if err = p.Process(ctx); !errors.Is(err, sql.ErrNoRows) {
			t.Fatalf("duplicate inbox: %v", err)
		}
		result := event(t, p.DB, order.ID)
		check(t, o.Complete(ctx, result))
		check(t, o.Complete(ctx, result))
		result.ID = rand.Text()
		*result.Success = !*result.Success
		check(t, o.Complete(ctx, result))
		got, err := o.Get(ctx, user, order.ID)
		check(t, err)
		if got.Status != tc.status {
			t.Fatal(got)
		}
		if tc.initial > 0 {
			balance(t, p, user, tc.left)
		}
		if tc.initial == 0 {
			if _, err = p.Balance(ctx, user); !errors.Is(err, sql.ErrNoRows) {
				t.Fatal("unexpected account")
			}
		}
		if tc.initial == 99 {
			_, err = p.TopUp(ctx, user, 100)
			check(t, err)
			e.ID = rand.Text()
			check(t, p.Receive(ctx, e))
			check(t, p.Process(ctx))
			balance(t, p, user, 199)
		}
	}
}

func concurrently(t *testing.T, n int, work func(int) error) {
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			if err := work(i); err != nil {
				t.Error(err)
			}
		}()
	}
	close(start)
	wg.Wait()
}

func TestConcurrency(t *testing.T) {
	o, p := stores(t)
	ctx := t.Context()
	for _, mode := range []string{"same-order", "overspend", "mixed"} {
		t.Run(mode, func(t *testing.T) {
			user := account(t, p, 100)
			var order orders.Order
			var err error
			for i := range 20 {
				if mode != "same-order" || i == 0 {
					order, err = o.Create(ctx, user, 10, "")
					check(t, err)
				}
				e := event(t, o.DB, order.ID)
				e.ID = rand.Text()
				check(t, p.Receive(ctx, e))
			}
			concurrently(t, 40, func(i int) error {
				if i < 20 {
					return p.Process(ctx)
				}
				if mode == "mixed" {
					_, err := p.TopUp(ctx, user, 10)
					return err
				}
				return nil
			})
			var count, paid int64
			check(t, p.DB.QueryRow(`
		SELECT count(*), count(*) FILTER(WHERE success)
		FROM payments JOIN inbox USING(event_id)
		WHERE user_id = $1
	`, user).Scan(&count, &paid))
			if mode == "same-order" {
				if count != 1 || paid != 1 {
					t.Fatal(count, paid)
				}
				balance(t, p, user, 90)
			} else {
				if count != 20 || paid < 10 {
					t.Fatal(count, paid)
				}
				if mode == "mixed" {
					balance(t, p, user, 300-paid*10)
				} else {
					if paid != 10 {
						t.Fatal(paid)
					}
					balance(t, p, user, 0)
				}
			}
		})
	}
}

func TestIsolationAndOverflow(t *testing.T) {
	o, p := stores(t)
	user := account(t, p, math.MaxInt64)
	h := p.Handler()
	if request(h, "POST", "/accounts", user, "").Code != 409 {
		t.Fatal("duplicate account")
	}
	if request(h, "POST", "/accounts/top-up", user, `{"amount":1}`).Code != 409 {
		t.Fatal("overflow")
	}
	balance(t, p, user, math.MaxInt64)
	other := rand.Text()
	if request(h, "GET", "/accounts/balance", other, "").Code != 404 {
		t.Fatal("foreign balance")
	}
	h = o.Handler()
	w := request(h, "POST", "/orders", user, `{"amount":42,"description":"tea"}`)
	if w.Code != 201 {
		t.Fatal(w.Body)
	}
	var order orders.Order
	check(t, json.Unmarshal(w.Body.Bytes(), &order))
	path := fmt.Sprintf("/orders/%d", order.ID)
	if request(h, "GET", path, other, "").Code != 404 || request(h, "GET", "/orders", other, "").Body.String() != "[]\n" {
		t.Fatal("foreign order")
	}
	if request(h, "GET", path, user, "").Code != 200 {
		t.Fatal("own order")
	}
}

func waitFor(t *testing.T, ready func() bool) {
	deadline := time.Now().Add(12 * time.Second)
	for time.Now().Before(deadline) {
		if ready() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("timeout")
}

func TestPaymentRollback(t *testing.T) {
	o, p := stores(t)
	ctx := t.Context()
	user := account(t, p, 100)
	order, err := o.Create(ctx, user, 60, "book")
	check(t, err)
	e := event(t, o.DB, order.ID)
	check(t, p.Receive(ctx, e))
	_, err = p.DB.Exec(fmt.Sprintf(`
		ALTER TABLE outbox ADD CONSTRAINT test_failure
		CHECK ((body->>'order_id')::bigint <> %d) NOT VALID
	`, order.ID))
	check(t, err)
	failure := p.Process(ctx)
	_, err = p.DB.Exec("ALTER TABLE outbox DROP CONSTRAINT test_failure")
	check(t, err)
	if failure == nil {
		t.Fatal("expected outbox failure")
	}
	balance(t, p, user, 100)
	check(t, p.Process(ctx))
	balance(t, p, user, 40)
	result := event(t, p.DB, order.ID)
	if !result.Valid(events.Completed) || !*result.Success {
		t.Fatal(result)
	}
}
