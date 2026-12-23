package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type fakePinger struct {
	err      error
	called   bool
	deadline bool
}

func (p *fakePinger) PingContext(ctx context.Context) error {
	p.called = true
	deadline, ok := ctx.Deadline()
	p.deadline = ok && time.Until(deadline) <= 2*time.Second
	return p.err
}

func TestHealth(t *testing.T) {
	db := &fakePinger{err: errors.New("database down")}
	tests := []struct {
		method string
		path   string
		status int
	}{
		{http.MethodGet, "/health", http.StatusOK},
		{http.MethodPost, "/health", http.StatusMethodNotAllowed},
		{http.MethodGet, "/unknown", http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.method+" "+tt.path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			probesHandler(db).ServeHTTP(rec, httptest.NewRequest(tt.method, tt.path, nil))
			if rec.Code != tt.status {
				t.Fatalf("status = %d, want %d", rec.Code, tt.status)
			}
			if tt.status == http.StatusOK {
				var body map[string]string
				if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
					t.Fatal(err)
				}
				if body["status"] != "ok" || len(body) != 1 {
					t.Fatalf("unexpected health response: %v", body)
				}
			}
		})
	}
	if db.called {
		t.Fatal("health must not ping database")
	}
}

func TestReady(t *testing.T) {
	for _, tt := range []struct {
		name   string
		method string
		err    error
		status int
		called bool
	}{
		{"ready", http.MethodGet, nil, http.StatusOK, true},
		{"unavailable", http.MethodGet, errors.New("secret database error"), http.StatusServiceUnavailable, true},
		{"method", http.MethodPost, nil, http.StatusMethodNotAllowed, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			db := &fakePinger{err: tt.err}
			rec := httptest.NewRecorder()
			probesHandler(db).ServeHTTP(rec, httptest.NewRequest(tt.method, "/ready", nil))
			if rec.Code != tt.status || db.called != tt.called {
				t.Fatalf("status = %d, ping called = %v", rec.Code, db.called)
			}
			if db.called && !db.deadline {
				t.Fatal("missing ping deadline")
			}
			if strings.Contains(rec.Body.String(), "secret database error") {
				t.Fatal("database error exposed")
			}
		})
	}
}
