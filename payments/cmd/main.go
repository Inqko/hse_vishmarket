package main

import (
	"vishmarket/internal/app"
	"vishmarket/internal/events"
	"vishmarket/payments"
)

func main() {
	db := app.Database()
	defer db.Close()
	s := payments.Store{DB: db}
	app.Run(db, s.Handler(), events.Requested, events.Completed, s.Receive, s.Process)
}
