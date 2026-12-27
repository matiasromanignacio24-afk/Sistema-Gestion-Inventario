package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSameOrigin(t *testing.T) {
	tests := []struct {
		name   string
		host   string
		origin string
		want   bool
	}{
		{name: "same origin", host: "localhost:8080", origin: "http://localhost:8080", want: true},
		{name: "different host", host: "localhost:8080", origin: "http://attacker.example", want: false},
		{name: "missing origin", host: "localhost:8080", origin: "", want: false},
		{name: "invalid origin", host: "localhost:8080", origin: "null", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "http://"+tt.host+"/", nil)
			r.Host = tt.host
			if tt.origin != "" {
				r.Header.Set("Origin", tt.origin)
			}
			if got := sameOrigin(r); got != tt.want {
				t.Fatalf("sameOrigin() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestCSRFProtection(t *testing.T) {
	called := false
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called = true
		w.WriteHeader(http.StatusNoContent)
	})
	handler := csrfProtection(next)

	request := httptest.NewRequest(http.MethodPost, "http://localhost:8080/login", nil)
	request.Host = "localhost:8080"
	request.Header.Set("Origin", "https://attacker.example")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusForbidden || called {
		t.Fatalf("cross-origin POST: status=%d next called=%v", recorder.Code, called)
	}

	request = httptest.NewRequest(http.MethodPost, "http://localhost:8080/login", nil)
	request.Host = "localhost:8080"
	request.Header.Set("Origin", "http://localhost:8080")
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusNoContent || !called {
		t.Fatalf("same-origin POST: status=%d next called=%v", recorder.Code, called)
	}
}
