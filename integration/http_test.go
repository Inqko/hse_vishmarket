package integration

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"vishmarket/orders"
	"vishmarket/payments"
)

func request(h http.Handler, method, path, user, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if user != "" {
		r.Header.Set("X-User-ID", user)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestInvalidRequests(t *testing.T) {
	o := orders.Store{}.Handler()
	p := payments.Store{}.Handler()
	for _, tc := range []struct {
		h                        http.Handler
		method, path, user, body string
		code                     int
	}{
		{o, "GET", "/orders", "", "", 400},
		{o, "GET", "/orders/-1", "alice", "", 400},
		{o, "POST", "/orders", "alice", `{"amount":-1}`, 400},
		{o, "POST", "/orders", "alice", `{"amount":5,"user_id":"bob"}`, 400},
		{p, "POST", "/accounts", "a b", "", 400},
		{p, "GET", "/accounts/top-up", "alice", "", 405},
		{p, "POST", "/accounts/top-up", "alice", `{"amount":0}`, 400},
		{p, "POST", "/accounts/top-up", "alice", `{"amount":1.1}`, 400},
		{p, "POST", "/accounts/top-up", "alice", `{"amount":9223372036854775808}`, 400},
		{p, "POST", "/accounts/top-up", "alice", `{"amount":5}{}`, 400},
	} {
		w := request(tc.h, tc.method, tc.path, tc.user, tc.body)
		if w.Code != tc.code {
			t.Errorf("%s %s %s: got %d", tc.method, tc.path, tc.body, w.Code)
		}
	}
}
