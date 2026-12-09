package securityheaders_test

import (
	"strings"
	"testing"

	"app/securityheaders"
)

func TestProductionPolicyAllowsOnlySelfAndPlaid(t *testing.T) {
	policy := securityheaders.ContentSecurityPolicy("abc", "")

	for _, want := range []string{
		"default-src 'self'",
		"script-src 'self' 'nonce-abc' https://cdn.plaid.com",
		"style-src 'self' 'nonce-abc'",
		"connect-src 'self' https://*.plaid.com",
		"frame-src https://cdn.plaid.com",
		"object-src 'none'",
		"frame-ancestors 'none'",
	} {
		if !strings.Contains(policy, want) {
			t.Errorf("policy %q is missing %q", policy, want)
		}
	}
	for _, unwanted := range []string{"localhost", "unsafe-inline", "unsafe-eval", "ws:", "blob:"} {
		if strings.Contains(policy, unwanted) {
			t.Errorf("production policy %q contains %q", policy, unwanted)
		}
	}
}

func TestDevPolicyAllowsTheViteServer(t *testing.T) {
	policy := securityheaders.ContentSecurityPolicy("abc", "http://localhost:5173")

	for _, want := range []string{
		"script-src 'self' 'nonce-abc' https://cdn.plaid.com http://localhost:5173",
		"style-src 'self' 'unsafe-inline' http://localhost:5173",
		"connect-src 'self' https://*.plaid.com http://localhost:5173 ws://localhost:5173",
		"worker-src 'self' blob:",
		"frame-ancestors 'none'",
	} {
		if !strings.Contains(policy, want) {
			t.Errorf("policy %q is missing %q", policy, want)
		}
	}
}

func TestDevPolicyIgnoresAMalformedHotURL(t *testing.T) {
	if got, want := securityheaders.ContentSecurityPolicy("abc", "not a url"), securityheaders.ContentSecurityPolicy("abc", ""); got != want {
		t.Errorf("policy with malformed dev server = %q, want production policy %q", got, want)
	}
}
