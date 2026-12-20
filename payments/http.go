package payments

import (
	"database/sql"
	"errors"
	"net/http"

	"vishmarket/internal/api"
)

func (s Store) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /accounts", s.create)
	mux.HandleFunc("POST /accounts/top-up", s.topUp)
	mux.HandleFunc("GET /accounts/balance", s.balance)
	return api.WithUser(mux)
}

func (s Store) create(w http.ResponseWriter, r *http.Request) {
	balance, err := s.Create(r.Context(), api.User(r))
	if errors.Is(err, sql.ErrNoRows) {
		api.Error(w, 409, "account already exists")
		return
	}
	respond(w, 201, balance, err)
}

func (s Store) topUp(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Amount int64 `json:"amount"`
	}
	if !api.Read(w, r, &body) {
		return
	}
	if body.Amount <= 0 {
		api.Error(w, 400, "amount must be positive")
		return
	}
	balance, err := s.TopUp(r.Context(), api.User(r), body.Amount)
	if errors.Is(err, ErrOverflow) {
		api.Error(w, 409, err.Error())
		return
	}
	respond(w, 200, balance, err)
}

func (s Store) balance(w http.ResponseWriter, r *http.Request) {
	balance, err := s.Balance(r.Context(), api.User(r))
	respond(w, 200, balance, err)
}

func respond(w http.ResponseWriter, status int, balance int64, err error) {
	if err != nil {
		api.Fail(w, err)
		return
	}
	api.JSON(w, status, map[string]int64{"balance": balance})
}
