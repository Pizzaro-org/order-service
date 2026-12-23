package server

import (
	"crypto/subtle"
	"net/http"
	"strings"
)

// New serves public probes and requires a service token for API requests.
func New(db pinger, api http.Handler, token string) http.Handler {
	return securedAPI(probesHandler(db), api, token)
}

func securedAPI(probes, api http.Handler, token string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			probes.ServeHTTP(w, r)
			return
		}
		if token == "" || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
		api.ServeHTTP(w, r)
	})
}
