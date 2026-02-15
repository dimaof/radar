package k8s

import (
	"fmt"
	"strings"

	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
)

// NewImpersonatedClient creates a K8s clientset that impersonates the given user.
// The user's identity is forwarded to the K8s API server via Impersonate headers,
// so all RBAC checks are performed against the impersonated user's permissions
// rather than the ServiceAccount's permissions.
//
// This enables per-user authorization in shared deployments (Phase 2).
//
// Parameters:
//   - user: the username to impersonate (from X-Forwarded-User header)
//   - groups: comma-separated or slice of group names (from X-Forwarded-Groups header)
func NewImpersonatedClient(user string, groups []string) (*kubernetes.Clientset, error) {
	baseConfig := GetConfig()
	if baseConfig == nil {
		return nil, fmt.Errorf("k8s base config not available")
	}

	if user == "" {
		// No user to impersonate — return the default client
		return GetClient(), nil
	}

	impConfig := rest.CopyConfig(baseConfig)
	impConfig.Impersonate = rest.ImpersonationConfig{
		UserName: user,
		Groups:   cleanGroups(groups),
	}

	return kubernetes.NewForConfig(impConfig)
}

// NewImpersonatedDynamicClient creates a dynamic K8s client that impersonates
// the given user. Used for CRD operations.
func NewImpersonatedDynamicClient(user string, groups []string) (dynamic.Interface, error) {
	baseConfig := GetConfig()
	if baseConfig == nil {
		return nil, fmt.Errorf("k8s base config not available")
	}

	if user == "" {
		return GetDynamicClient(), nil
	}

	impConfig := rest.CopyConfig(baseConfig)
	impConfig.Impersonate = rest.ImpersonationConfig{
		UserName: user,
		Groups:   cleanGroups(groups),
	}

	return dynamic.NewForConfig(impConfig)
}

// cleanGroups removes empty entries from a groups slice.
func cleanGroups(groups []string) []string {
	if len(groups) == 0 {
		return nil
	}
	cleaned := make([]string, 0, len(groups))
	for _, g := range groups {
		g = strings.TrimSpace(g)
		if g != "" {
			cleaned = append(cleaned, g)
		}
	}
	if len(cleaned) == 0 {
		return nil
	}
	return cleaned
}
