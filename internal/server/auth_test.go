package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestUserFromContext(t *testing.T) {
	ctx := context.WithValue(context.Background(), userContextKey, "test-user")
	if got := UserFromContext(ctx); got != "test-user" {
		t.Errorf("UserFromContext() = %q, want %q", got, "test-user")
	}
}

func TestUserFromContext_Empty(t *testing.T) {
	if got := UserFromContext(context.Background()); got != "" {
		t.Errorf("UserFromContext() = %q, want empty string", got)
	}
}

func TestEmailFromContext(t *testing.T) {
	ctx := context.WithValue(context.Background(), emailContextKey, "user@example.com")
	if got := EmailFromContext(ctx); got != "user@example.com" {
		t.Errorf("EmailFromContext() = %q, want %q", got, "user@example.com")
	}
}

func TestGroupsFromContext(t *testing.T) {
	ctx := context.WithValue(context.Background(), groupsContextKey, []string{"admin", "dev"})
	got := GroupsFromContext(ctx)
	if len(got) != 2 || got[0] != "admin" || got[1] != "dev" {
		t.Errorf("GroupsFromContext() = %v, want [admin dev]", got)
	}
}

func TestGroupsFromContext_Empty(t *testing.T) {
	got := GroupsFromContext(context.Background())
	if got != nil {
		t.Errorf("GroupsFromContext() = %v, want nil", got)
	}
}

func newTestServer(authRequired bool) *Server {
	return &Server{
		authConfig: AuthConfig{Required: authRequired},
	}
}

func TestAuthMiddleware_ExtractsHeaders(t *testing.T) {
	s := newTestServer(false)

	handler := s.authMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user := UserFromContext(r.Context())
		email := EmailFromContext(r.Context())
		groups := GroupsFromContext(r.Context())

		if user != "test-user" {
			t.Errorf("expected user 'test-user', got %q", user)
		}
		if email != "test@example.com" {
			t.Errorf("expected email 'test@example.com', got %q", email)
		}
		if len(groups) != 2 || groups[0] != "admin" || groups[1] != "dev" {
			t.Errorf("expected groups [admin dev], got %v", groups)
		}
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest("GET", "/api/test", nil)
	req.Header.Set("X-Forwarded-User", "test-user")
	req.Header.Set("X-Forwarded-Email", "test@example.com")
	req.Header.Set("X-Forwarded-Groups", "admin,dev")
	rr := httptest.NewRecorder()

	handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}
}

func TestAuthMiddleware_NotRequired_PassesThrough(t *testing.T) {
	s := newTestServer(false)

	called := false
	handler := s.authMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest("GET", "/api/test", nil)
	rr := httptest.NewRecorder()

	handler.ServeHTTP(rr, req)
	if !called {
		t.Error("handler should be called when auth is not required")
	}
	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}
}

func TestParseGroups_Comma(t *testing.T) {
	groups := parseGroups("admin,dev,viewers")
	if len(groups) != 3 || groups[0] != "admin" || groups[1] != "dev" || groups[2] != "viewers" {
		t.Errorf("parseGroups(\"admin,dev,viewers\") = %v", groups)
	}
}

func TestParseGroups_Pipe(t *testing.T) {
	groups := parseGroups("admin|dev|viewers")
	if len(groups) != 3 || groups[0] != "admin" || groups[1] != "dev" || groups[2] != "viewers" {
		t.Errorf("parseGroups(\"admin|dev|viewers\") = %v", groups)
	}
}

func TestParseGroups_Trimming(t *testing.T) {
	groups := parseGroups(" admin , dev , ")
	if len(groups) != 2 || groups[0] != "admin" || groups[1] != "dev" {
		t.Errorf("parseGroups with spaces = %v", groups)
	}
}

func TestCheckWebSocketOrigin_NoOrigin(t *testing.T) {
	req := httptest.NewRequest("GET", "/ws", nil)
	if !checkWebSocketOrigin(req) {
		t.Error("expected true when no Origin header is set")
	}
}

func TestCheckWebSocketOrigin_SameHost(t *testing.T) {
	req := httptest.NewRequest("GET", "/ws", nil)
	req.Host = "example.com"
	req.Header.Set("Origin", "http://example.com")
	if !checkWebSocketOrigin(req) {
		t.Error("expected true when origin matches request host")
	}
}

func TestCheckWebSocketOrigin_DifferentHost(t *testing.T) {
	req := httptest.NewRequest("GET", "/ws", nil)
	req.Host = "example.com"
	req.Header.Set("Origin", "http://evil.com")
	if checkWebSocketOrigin(req) {
		t.Error("expected false when origin does not match request host")
	}
}

func TestCheckWebSocketOrigin_Localhost(t *testing.T) {
	tests := []struct {
		host   string
		origin string
	}{
		{"localhost:8080", "http://localhost:3000"},
		{"127.0.0.1:8080", "http://127.0.0.1:3000"},
		{"localhost:8080", "http://localhost:8080"},
	}

	for _, tt := range tests {
		req := httptest.NewRequest("GET", "/ws", nil)
		req.Host = tt.host
		req.Header.Set("Origin", tt.origin)
		if !checkWebSocketOrigin(req) {
			t.Errorf("expected true for host=%q origin=%q (localhost bypass)", tt.host, tt.origin)
		}
	}
}

func TestParseResourceFromPath(t *testing.T) {
	tests := []struct {
		path     string
		expected string
	}{
		{"/api/resources/deployments/default/my-app", "resources/deployments/default/my-app"},
		{"/api/pods/default/nginx/exec", "pods/default/nginx/exec"},
		{"/api/health", "health"},
	}

	for _, tt := range tests {
		got := parseResourceFromPath(tt.path)
		if got != tt.expected {
			t.Errorf("parseResourceFromPath(%q) = %q, want %q", tt.path, got, tt.expected)
		}
	}
}
