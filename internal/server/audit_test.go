package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAuditMiddleware_SkipsGET(t *testing.T) {
	s := newTestServer(false)
	handler := s.auditMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest("GET", "/api/resource", nil)
	ctx := context.WithValue(req.Context(), userContextKey, "test-user")
	req = req.WithContext(ctx)
	rr := httptest.NewRecorder()

	handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200 for GET (non-mutating), got %d", rr.Code)
	}
}

func TestAuditMiddleware_LogsPOST(t *testing.T) {
	s := newTestServer(false)
	handler := s.auditMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
	}))

	req := httptest.NewRequest("POST", "/api/namespaces/default/pods", nil)
	ctx := context.WithValue(req.Context(), userContextKey, "admin-user")
	ctx = context.WithValue(ctx, emailContextKey, "admin@example.com")
	req = req.WithContext(ctx)
	rr := httptest.NewRecorder()

	handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusCreated {
		t.Errorf("expected status 201 for POST, got %d", rr.Code)
	}
}

func TestAuditMiddleware_NoUser_SkipsAudit(t *testing.T) {
	s := newTestServer(false)
	handler := s.auditMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest("DELETE", "/api/resource/1", nil)
	rr := httptest.NewRecorder()

	handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}
}
