package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFetchPoliciesReadsItemsAndDefault(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/policies" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		if r.Header.Get("X-API-Key") != "pk_test" {
			t.Errorf("missing api key: %q", r.Header.Get("X-API-Key"))
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"default_id": 2,
			"items": []map[string]any{
				{"id": 2, "name": "主存储", "type": "webdav", "driver_label": "WebDAV", "is_default": true},
				{"id": 5, "name": "备用", "type": "celine", "driver_label": "思琳中国"},
			},
		})
	}))
	defer server.Close()

	policies, err := fetchPolicies(Profile{BaseURL: server.URL, APIKey: "pk_test"})
	if err != nil {
		t.Fatalf("fetch policies: %v", err)
	}
	if len(policies) != 2 || policies[0].ID != 2 || policies[1].DriverLabel != "思琳中国" {
		t.Fatalf("unexpected policies: %+v", policies)
	}
}

func TestPolicyDisplayNameFallsBackToName(t *testing.T) {
	if got := policyDisplayName(PolicyInfo{Name: "备用"}); got != "备用" {
		t.Errorf("display name = %q", got)
	}
	if got := policyDisplayName(PolicyInfo{Name: "备用", DriverLabel: "思琳中国"}); got != "备用 (思琳中国)" {
		t.Errorf("display name = %q", got)
	}
}

func TestPolicyLabelUsesConfiguredID(t *testing.T) {
	id := int64(5)
	policies := []PolicyInfo{{ID: 5, Name: "备用", DriverLabel: "思琳中国"}}
	if got := policyLabel(Profile{PolicyID: &id}, policies); got != "备用 (思琳中国)" {
		t.Errorf("label = %q", got)
	}
	if got := policyLabel(Profile{}, policies); got != defaultPolicyLabel {
		t.Errorf("default label = %q", got)
	}
	missing := int64(9)
	if got := policyLabel(Profile{PolicyID: &missing}, policies); got != "策略 #9" {
		t.Errorf("missing label = %q", got)
	}
}

func TestAPIBaseHandlesRootAndPrefixedURLs(t *testing.T) {
	cases := map[string]string{
		"https://example.com":         "https://example.com/api/v1",
		"https://example.com/":        "https://example.com/api/v1",
		"https://example.com/api/v1":  "https://example.com/api/v1",
		"https://example.com/api/v1/": "https://example.com/api/v1",
	}
	for input, want := range cases {
		if got := apiBase(input); got != want {
			t.Errorf("apiBase(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestFetchPoliciesExplainsMissingEndpoint(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer server.Close()

	_, err := fetchPolicies(Profile{BaseURL: server.URL, APIKey: "pk_test"})
	if err == nil || !strings.Contains(err.Error(), "升级服务端") {
		t.Fatalf("unexpected error: %v", err)
	}
}
