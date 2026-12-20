package events

import "testing"

func TestEventValidation(t *testing.T) {
	e := Event{ID: "event-1", Type: Requested, OrderID: 1, UserID: "alice", Amount: 10}
	if !e.Valid(Requested) || e.Valid(Completed) {
		t.Fatal(e)
	}
	e.Type = Completed
	if e.Valid(Completed) {
		t.Fatal("missing success")
	}
	e.Success = new(bool)
	if !e.Valid(Completed) {
		t.Fatal("false is a valid result")
	}
	e.Amount = -1
	if e.Valid(Completed) {
		t.Fatal("negative amount")
	}
	e.Amount = 1
	e.ID = ""
	if e.Valid(Completed) {
		t.Fatal("missing event_id")
	}
}
