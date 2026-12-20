package orders

import (
	"net/http"
	"strconv"
	"strings"

	"vishmarket/internal/api"
)

func (s Store) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /orders", s.create)
	mux.HandleFunc("GET /orders", s.list)
	mux.HandleFunc("GET /orders/{id}", s.get)
	return api.WithUser(mux)
}

func (s Store) create(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Amount      int64  `json:"amount"`
		Description string `json:"description"`
	}
	if !api.Read(w, r, &body) {
		return
	}
	if body.Amount <= 0 || strings.ContainsRune(body.Description, 0) {
		api.Error(w, 400, "invalid amount or description")
		return
	}
	order, err := s.Create(r.Context(), api.User(r), body.Amount, body.Description)
	if err != nil {
		api.Fail(w, err)
		return
	}
	api.JSON(w, 201, order)
}

func (s Store) list(w http.ResponseWriter, r *http.Request) {
	list, err := s.List(r.Context(), api.User(r))
	if err != nil {
		api.Fail(w, err)
		return
	}
	api.JSON(w, 200, list)
}

func (s Store) get(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		api.Error(w, 400, "invalid order id")
		return
	}
	order, err := s.Get(r.Context(), api.User(r), id)
	if err != nil {
		api.Fail(w, err)
		return
	}
	api.JSON(w, 200, order)
}
