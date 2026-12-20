package app

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	_ "github.com/lib/pq"
	amqp "github.com/rabbitmq/amqp091-go"

	"vishmarket/internal/broker"
)

func Database() *sql.DB {
	db, err := sql.Open("postgres", os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	db.SetMaxOpenConns(25)
	if err = db.Ping(); err != nil {
		log.Fatal(err)
	}
	return db
}

func Run(db *sql.DB, handler http.Handler, in, out string, receive broker.Handler, process func(context.Context) error) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var wg sync.WaitGroup
	start := func(f func()) {
		wg.Add(1)
		go func() { defer wg.Done(); f() }()
	}
	url := os.Getenv("AMQP_URL")
	start(func() {
		broker.Run(ctx, url, in, func(ch *amqp.Channel) error { return broker.Consume(ctx, ch, in, receive) })
	})
	start(func() {
		broker.Run(ctx, url, out, func(ch *amqp.Channel) error { return broker.Publish(ctx, db, ch, out) })
	})
	if process != nil {
		start(func() { poll(ctx, process) })
	}

	mux := http.NewServeMux()
	mux.Handle("/", handler)
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		if db.PingContext(r.Context()) != nil {
			w.WriteHeader(503)
		}
	})
	server := http.Server{Addr: ":8080", Handler: mux, ReadTimeout: 10 * time.Second, WriteTimeout: 15 * time.Second}
	start(func() {
		if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
			log.Print(err)
			stop()
		}
	})
	<-ctx.Done()
	deadline, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := server.Shutdown(deadline); err != nil {
		log.Print(err)
	}
	wg.Wait()
}

func poll(ctx context.Context, process func(context.Context) error) {
	for ctx.Err() == nil {
		err := process(ctx)
		if err == nil {
			continue
		}
		delay := 150 * time.Millisecond
		if !errors.Is(err, sql.ErrNoRows) {
			log.Print(err)
			delay = time.Second
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}
