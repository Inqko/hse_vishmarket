package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestRoutes(t *testing.T) {
	t.Setenv("ORDERS_URL", "http://orders:8080")
	t.Setenv("PAYMENTS_URL", "http://payments:8080")
	for path, host := range map[string]string{
		"/orders": "orders:8080", "/orders/7": "orders:8080",
		"/accounts": "payments:8080", "/accounts/top-up": "payments:8080", "/accounts/balance": "payments:8080",
	} {
		handler := routes(transport(func(r *http.Request) (*http.Response, error) {
			if r.URL.Host != host || r.URL.Path != path || r.Header.Get("X-User-ID") != "alice" {
				t.Fatal(r.URL, r.Header)
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("ok"))}, nil
		}))
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", path, nil)
		r.Header.Set("X-User-ID", "alice")
		handler.ServeHTTP(w, r)
		if w.Code != 200 || w.Body.String() != "ok" {
			t.Fatal(w.Code, w.Body)
		}
	}
}
