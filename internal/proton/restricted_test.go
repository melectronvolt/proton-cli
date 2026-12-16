//go:build restricted

package proton

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
)

func TestRestrictedAPI(t *testing.T) {
	for _, family := range []string{"auth", "core", "calendar", "contacts", "mail", "drive", "domains", "meet", "kt", "account", "importer"} {
		u, err := url.Parse(DefaultBaseURL + "/" + family + "/v1/items?key=value")
		if err != nil || !allowedAPI(u) {
			t.Fatalf("missing family %s", family)
		}
	}
	for _, raw := range []string{"https://example.invalid/api/core/v4/users", "http://mail.proton.me/api/auth/v4",
		DefaultBaseURL + "/pass/v1", DefaultBaseURL + "/mail/../pass/v1", DefaultBaseURL + "/mail/%2e%2e/pass",
		DefaultBaseURL + "/%70ass/v1", DefaultBaseURL + "/mail/%252e%252e/pass", DefaultBaseURL + "/new-product"} {
		u, err := url.Parse(raw)
		if err != nil || allowedAPI(u) {
			t.Fatalf("unexpected URL policy for %s", raw)
		}
	}
	// A fake transport ensures that even a regression never contacts a service.
	recorder := &knocking{t: t, to: "http://127.0.0.1:0"}
	client := New(Options{HTTPClient: &http.Client{Transport: recorder}})
	resp, err := client.hc.Get(DefaultBaseURL + "/pass/v1")
	if resp != nil {
		_ = resp.Body.Close()
	}
	if !errors.Is(err, errRestricted) || len(recorder.hosts) != 0 {
		t.Fatalf("Pass request reached transport: %v", err)
	}
	if err := client.Elevate(t.Context(), ScopePass, ScopeCredentials{}); !errors.Is(err, errRestricted) {
		t.Fatal("Pass scope accepted")
	}
}

func TestRestrictedRedirect(t *testing.T) {
	stub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/mail/v4/messages" {
			t.Errorf("unexpected request %s", r.URL.Path)
		}
		http.Redirect(w, r, DefaultBaseURL+"/pass/v1", http.StatusTemporaryRedirect)
	}))
	defer stub.Close()
	recorder := &knocking{t: t, to: stub.URL}
	client := New(Options{HTTPClient: &http.Client{Transport: recorder}})
	resp, err := client.hc.Get(DefaultBaseURL + "/mail/v4/messages")
	if resp != nil {
		_ = resp.Body.Close()
	}
	if !errors.Is(err, errRestricted) || len(recorder.hosts) != 1 {
		t.Fatalf("expected exactly one authorized request, got %d: %v", len(recorder.hosts), err)
	}
}

// TestRestrictedRecordedRoutes checks the upstream inventory offline. New
// product families need review before a build can be distributed.
func TestRestrictedRecordedRoutes(t *testing.T) {
	inventory, err := os.ReadFile("../../tests/api-coverage.golden")
	if err != nil {
		t.Fatal(err)
	}
	var blocked, permitted int
	for line := range strings.Lines(string(inventory)) {
		_, path, ok := strings.Cut(strings.TrimSpace(line), " ")
		if !ok {
			t.Fatalf("invalid inventory line %q", line)
		}
		u, err := url.Parse(DefaultBaseURL + path)
		if err != nil {
			t.Fatal(err)
		}
		denied := strings.HasPrefix(path, "/pass/")
		if denied == allowedAPI(u) {
			t.Errorf("unexpected policy for %s", path)
		}
		if denied {
			blocked++
		} else {
			permitted++
		}
	}
	if blocked == 0 || permitted == 0 {
		t.Fatal("incomplete route inventory")
	}
	t.Logf("%d permitted API paths, %d blocked Pass paths", permitted, blocked)
}
