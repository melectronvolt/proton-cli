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
	for _, family := range []string{"auth", "core", "calendar", "contacts", "mail", "drive", "domains", "meet", "kt", "account", "importer", "pass"} {
		u, err := url.Parse(DefaultBaseURL + "/" + family + "/v1/items?key=value")
		if err != nil || !allowedAPI(u) {
			t.Fatalf("missing family %s", family)
		}
	}
	for _, raw := range []string{"https://example.invalid/api/core/v4/users", "http://mail.proton.me/api/auth/v4",
		"https://example.invalid/api/pass/v1", DefaultBaseURL + "/mail/../pass/v1", DefaultBaseURL + "/mail/%2e%2e/pass",
		DefaultBaseURL + "/pass/%252e%252e/other", DefaultBaseURL + "/mail/%252e%252e/pass", DefaultBaseURL + "/new-product"} {
		u, err := url.Parse(raw)
		if err != nil || allowedAPI(u) {
			t.Fatalf("unexpected URL policy for %s", raw)
		}
	}
	if worthRepeating(&NetworkError{Err: errRestricted}) {
		t.Fatal("retrying a local policy refusal")
	}
	// Le faux transport garantit que le test reste hors ligne.
	recorder := &knocking{t: t, to: "http://127.0.0.1:0"}
	client := NewSession(Options{HTTPClient: &http.Client{Transport: recorder}})
	resp, err := client.hc.Get(DefaultBaseURL + "/new-product/v1")
	if resp != nil {
		_ = resp.Body.Close()
	}
	if !errors.Is(err, errRestricted) || len(recorder.hosts) != 0 {
		t.Fatalf("unapproved request reached transport: %v", err)
	}
}

func TestRestrictedRedirect(t *testing.T) {
	stub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/mail/v4/messages" {
			t.Errorf("unexpected request %s", r.URL.Path)
		}
		http.Redirect(w, r, DefaultBaseURL+"/new-product/v1", http.StatusTemporaryRedirect)
	}))
	defer stub.Close()
	recorder := &knocking{t: t, to: stub.URL}
	client := NewSession(Options{HTTPClient: &http.Client{Transport: recorder}})
	resp, err := client.hc.Get(DefaultBaseURL + "/mail/v4/messages")
	if resp != nil {
		_ = resp.Body.Close()
	}
	if !errors.Is(err, errRestricted) || len(recorder.hosts) != 1 {
		t.Fatalf("expected exactly one authorized request, got %d: %v", len(recorder.hosts), err)
	}
}

// Vérifier hors ligne les routes recensées dans le projet d'origine.
// Un nouveau service doit être examiné avant diffusion.
func TestRestrictedRecordedRoutes(t *testing.T) {
	inventory, err := os.ReadFile("../../tests/api-coverage.golden")
	if err != nil {
		t.Fatal(err)
	}
	var vault, other int
	for line := range strings.Lines(string(inventory)) {
		_, path, ok := strings.Cut(strings.TrimSpace(line), " ")
		if !ok {
			t.Fatalf("invalid inventory line %q", line)
		}
		u, err := url.Parse(DefaultBaseURL + path)
		if err != nil {
			t.Fatal(err)
		}
		if !allowedAPI(u) {
			t.Errorf("unexpected policy for %s", path)
		}
		if strings.HasPrefix(path, "/pass/") {
			vault++
		} else {
			other++
		}
	}
	if vault == 0 || other == 0 {
		t.Fatal("incomplete route inventory")
	}
	t.Logf("%d API paths, including %d subject to Proton Pass authorization", other+vault, vault)
}

// Les données du test sont artificielles. Le transport dirige toutes les
// requêtes vers un serveur local, même pour le renouvellement de session.
func TestRestrictedPassChallenge(t *testing.T) {
	const sample = "local test only"
	srv := newExtraPasswordServer(t, sample)
	recorded := &knocking{t: t, to: srv.URL}
	c := NewSession(Options{HTTPClient: &http.Client{Transport: recorded}})
	c.SetTokens("uid", "stale-token", "refresh-token")
	if err := c.Elevate(t.Context(), ScopePass, ScopeCredentials{Password: []byte(sample)}); err != nil {
		t.Fatal(err)
	}
	if srv.refreshed != 1 {
		t.Errorf("want one renewal, got %d", srv.refreshed)
	}
}
