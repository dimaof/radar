package server

import (
	"context"
	"log"
	"net/http"
	"net/url"
	"strings"

	"github.com/skyhook-io/radar/internal/k8s"
)

// Context keys for authenticated user identity (set by OAuth2 Proxy headers).
type contextKey int

const (
	userContextKey   contextKey = iota
	emailContextKey
	groupsContextKey
)

// AuthConfig holds authentication configuration.
type AuthConfig struct {
	// Required rejects unauthenticated requests with 401 when true.
	// Only enforced when running in-cluster; local mode always skips auth.
	Required bool

	// TrustedProxyHeaders enables reading X-Forwarded-* auth headers.
	// Automatically true when Required is true.
	TrustedProxyHeaders bool
}

// UserFromContext returns the authenticated username from the request context.
// Returns empty string if no user is authenticated.
func UserFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(userContextKey).(string); ok {
		return v
	}
	return ""
}

// EmailFromContext returns the authenticated user's email from the request context.
func EmailFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(emailContextKey).(string); ok {
		return v
	}
	return ""
}

// GroupsFromContext returns the authenticated user's groups from the request context.
func GroupsFromContext(ctx context.Context) []string {
	if v, ok := ctx.Value(groupsContextKey).([]string); ok {
		return v
	}
	return nil
}

// authMiddleware reads proxy authentication headers and optionally enforces auth.
//
// When running locally (not in-cluster), auth is NEVER enforced regardless of
// configuration — this preserves the zero-friction local dev experience.
//
// When running in-cluster with AuthConfig.Required=true, requests without
// X-Forwarded-User headers are rejected with 401.
//
// Regardless of enforcement, if proxy headers are present they are always
// parsed and injected into the request context for downstream use (audit
// logging, K8s impersonation, etc.).
func (s *Server) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user := r.Header.Get("X-Forwarded-User")
		email := r.Header.Get("X-Forwarded-Email")
		groups := r.Header.Get("X-Forwarded-Groups")

		// Enforce auth only when in-cluster AND auth is required
		if s.authConfig.Required && k8s.IsInCluster() && user == "" {
			http.Error(w, "Authentication required", http.StatusUnauthorized)
			return
		}

		// Inject identity into context if present (always, even if not required)
		if user != "" {
			ctx := r.Context()
			ctx = context.WithValue(ctx, userContextKey, user)
			if email != "" {
				ctx = context.WithValue(ctx, emailContextKey, email)
			}
			if groups != "" {
				parsedGroups := parseGroups(groups)
				ctx = context.WithValue(ctx, groupsContextKey, parsedGroups)
			}
			r = r.WithContext(ctx)
		}

		next.ServeHTTP(w, r)
	})
}

// parseGroups splits the X-Forwarded-Groups header value into a slice.
// OAuth2 Proxy sends groups as a comma-separated or pipe-separated list.
func parseGroups(raw string) []string {
	// OAuth2 Proxy may use comma or pipe as separator
	var parts []string
	if strings.Contains(raw, "|") {
		parts = strings.Split(raw, "|")
	} else {
		parts = strings.Split(raw, ",")
	}

	groups := make([]string, 0, len(parts))
	for _, g := range parts {
		g = strings.TrimSpace(g)
		if g != "" {
			groups = append(groups, g)
		}
	}
	return groups
}

// checkWebSocketOrigin validates the Origin header for WebSocket upgrade requests.
// This fixes SEC-005 (Cross-Site WebSocket Hijacking).
//
// Allowed origins:
//   - Same-origin (Origin host matches request Host)
//   - localhost / 127.0.0.1 origins (for local development)
//   - Missing Origin header (some WebSocket clients don't send it)
func checkWebSocketOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		// No origin header — allow (non-browser clients, e.g. CLI tools)
		return true
	}

	parsedOrigin, err := url.Parse(origin)
	if err != nil {
		log.Printf("[auth] Rejected WebSocket: invalid Origin header: %s", origin)
		return false
	}

	originHost := parsedOrigin.Hostname()

	// Always allow localhost origins (local dev)
	if originHost == "localhost" || originHost == "127.0.0.1" || originHost == "::1" {
		return true
	}

	// Allow same-origin: Origin host must match the request Host
	requestHost := r.Host
	if h, _, ok := strings.Cut(requestHost, ":"); ok {
		requestHost = h
	}

	if originHost == requestHost {
		return true
	}

	log.Printf("[auth] Rejected WebSocket: cross-origin request from %s to %s", origin, r.Host)
	return false
}
