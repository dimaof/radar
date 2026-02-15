package server

import (
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

// auditMiddleware logs structured audit entries for mutating API requests.
// Only logs when a user identity is present in the context (i.e., auth is active).
//
// Logged information:
//   - Timestamp
//   - User identity (from proxy headers)
//   - HTTP method and path
//   - Affected K8s resource (parsed from URL)
//   - Response status code
//   - Duration
func (s *Server) auditMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Only audit mutating requests (POST, PUT, DELETE)
		if r.Method == http.MethodGet || r.Method == http.MethodOptions || r.Method == http.MethodHead {
			next.ServeHTTP(w, r)
			return
		}

		user := UserFromContext(r.Context())
		if user == "" {
			// No user identity — skip audit (local mode or no auth)
			next.ServeHTTP(w, r)
			return
		}

		start := time.Now()

		// Wrap response writer to capture status code
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		next.ServeHTTP(ww, r)

		duration := time.Since(start)
		status := ww.Status()

		// Extract resource info from URL path
		resource := parseResourceFromPath(r.URL.Path)
		groups := GroupsFromContext(r.Context())

		log.Printf("[audit] user=%s groups=%v method=%s path=%s resource=%s status=%d duration=%s",
			user,
			groups,
			r.Method,
			r.URL.Path,
			resource,
			status,
			duration.Round(time.Millisecond),
		)
	})
}

// parseResourceFromPath extracts a human-readable resource description from an API path.
// Example: "/api/resources/deployments/default/my-app" → "deployments/default/my-app"
func parseResourceFromPath(path string) string {
	// Strip /api/ prefix
	path = strings.TrimPrefix(path, "/api/")

	// Common patterns:
	//   resources/{kind}/{namespace}/{name} → kind/namespace/name
	//   pods/{namespace}/{name}/exec → pods/namespace/name/exec
	//   workloads/{kind}/{namespace}/{name}/restart → workloads/kind/namespace/name/restart
	//   cronjobs/{namespace}/{name}/trigger → cronjobs/namespace/name/trigger
	//   portforwards → portforwards
	//   helm/* → helm/*
	//   flux/* → flux/*
	//   argo/* → argo/*
	//   contexts/{name} → contexts/name

	// For specific resource operations, use chi URL params if available
	parts := strings.Split(path, "/")
	if len(parts) > 3 {
		// Truncate to keep it readable: kind/namespace/name[/action]
		return strings.Join(parts[:min(len(parts), 5)], "/")
	}

	return path
}

// getK8sClientsForRequest returns the appropriate K8s client for the request.
// When impersonation is enabled and a user identity is present, returns an
// impersonated client. Otherwise returns the shared global client.
func (s *Server) getK8sClientsFromContext(r *http.Request) (user string, groups []string) {
	if !s.impersonationEnabled {
		return "", nil
	}
	user = UserFromContext(r.Context())
	groups = GroupsFromContext(r.Context())
	return user, groups
}

// extractRouteContext extracts chi URL parameters for audit enrichment
func extractRouteContext(r *http.Request) string {
	kind := chi.URLParam(r, "kind")
	namespace := chi.URLParam(r, "namespace")
	name := chi.URLParam(r, "name")

	parts := make([]string, 0, 3)
	if kind != "" {
		parts = append(parts, kind)
	}
	if namespace != "" {
		parts = append(parts, namespace)
	}
	if name != "" {
		parts = append(parts, name)
	}

	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, "/")
}
