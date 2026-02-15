package k8s

import (
	"testing"
)

func TestNewImpersonatedClient_NoConfig(t *testing.T) {
	// When GetConfig() returns nil (no cluster connection), should return an error
	if GetConfig() != nil {
		t.Skip("skipping: k8s config is available (running in-cluster)")
	}
	_, err := NewImpersonatedClient("test-user", nil)
	if err == nil {
		t.Error("expected error when k8s config is nil")
	}
}

func TestNewImpersonatedDynamicClient_NoConfig(t *testing.T) {
	if GetConfig() != nil {
		t.Skip("skipping: k8s config is available (running in-cluster)")
	}
	_, err := NewImpersonatedDynamicClient("test-user", nil)
	if err == nil {
		t.Error("expected error when k8s config is nil")
	}
}

func TestCleanGroups(t *testing.T) {
	tests := []struct {
		input    []string
		expected int // expected number of groups
	}{
		{nil, 0},
		{[]string{}, 0},
		{[]string{"admin"}, 1},
		{[]string{"admin", "dev"}, 2},
		{[]string{"admin", "", "dev"}, 2},
		{[]string{" admin ", " dev "}, 2},
		{[]string{"", "", ""}, 0},
	}

	for _, tt := range tests {
		got := cleanGroups(tt.input)
		gotLen := len(got)
		if tt.expected == 0 && got != nil {
			t.Errorf("cleanGroups(%v) = %v, want nil", tt.input, got)
		} else if gotLen != tt.expected {
			t.Errorf("cleanGroups(%v) len = %d, want %d", tt.input, gotLen, tt.expected)
		}
	}
}
