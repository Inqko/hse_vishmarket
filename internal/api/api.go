package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"

	"vishmarket/internal/events"
)

func User(r *http.Request) string { return r.Header.Get("X-User-ID") }

func WithUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if len(r.Header.Values("X-User-ID")) != 1 || !events.ValidID.MatchString(User(r)) {
			Error(w, 400, "invalid X-User-ID")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func Read(w http.ResponseWriter, r *http.Request, dst any) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536))
	d.DisallowUnknownFields()
	if d.Decode(dst) != nil || d.Decode(new(any)) != io.EOF {
		Error(w, 400, "invalid JSON")
		return false
	}
	return true
}

func JSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Print(err)
	}
}

func Error(w http.ResponseWriter, code int, msg string) {
	JSON(w, code, map[string]string{"error": msg})
}

func Fail(w http.ResponseWriter, err error) {
	if errors.Is(err, sql.ErrNoRows) {
		Error(w, 404, "not found")
		return
	}
	log.Print(err)
	Error(w, 500, "internal error")
}
