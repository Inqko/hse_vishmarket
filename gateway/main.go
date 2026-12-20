package main

import (
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"time"
)

func routes(transport http.RoundTripper) http.Handler {
	mux := http.NewServeMux()
	for path, key := range map[string]string{"/orders": "ORDERS_URL", "/accounts": "PAYMENTS_URL"} {
		target, err := url.Parse(os.Getenv(key))
		if err != nil || target.Host == "" {
			log.Fatalf("invalid %s", key)
		}
		proxy := httputil.NewSingleHostReverseProxy(target)
		proxy.Transport = transport
		mux.Handle(path, proxy)
		mux.Handle(path+"/", proxy)
	}
	return mux
}

func main() {
	server := http.Server{Addr: ":8080", Handler: routes(http.DefaultTransport), ReadTimeout: 10 * time.Second, WriteTimeout: 20 * time.Second}
	log.Fatal(server.ListenAndServe())
}
