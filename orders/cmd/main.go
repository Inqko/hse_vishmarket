package main

import (
	"vishmarket/internal/app"
	"vishmarket/internal/events"
	"vishmarket/orders"
)

func main() {
	db := app.Database()
	defer db.Close()
	s := orders.Store{DB: db}
	app.Run(db, s.Handler(), events.Completed, events.Requested, s.Complete, nil)
}
