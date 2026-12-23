package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestInternalAPI(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) })
	h := securedAPI(ok, ok, "internal")
	for _, c := range []struct {
		path, auth string
		status     int
	}{
		{"/health", "", 204}, {"/api/private", "", 401}, {"/api/private", "Bearer wrong", 401}, {"/api/private", "Bearer internal", 204},
	} {
		r := httptest.NewRequest("GET", c.path, nil)
		r.Header.Set("Authorization", c.auth)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != c.status {
			t.Fatalf("%s: %d", c.path, w.Code)
		}
	}
}
