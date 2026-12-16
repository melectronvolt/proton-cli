//go:build restricted

package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/roman-16/proton-cli/internal/account/session"
	"github.com/roman-16/proton-cli/internal/config"
	"github.com/roman-16/proton-cli/internal/profile"
	"github.com/roman-16/proton-cli/internal/service/account"
)

// Même une adresse enregistrée avant la mise à jour ne doit jamais recevoir
// les identifiants. Le serveur local n'est là que pour détecter une régression.
func TestRestrictedSessionClients(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	stub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Error("session sent to another server")
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer stub.Close()
	name := profile.MustParse("work")
	saveTestSession(t, "work", "uid", stub.URL)
	a, err := New(Options{Resolved: config.Resolved{Profile: name, NoInput: true, NoLog: true}, APIURL: stub.URL})
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	_, read := a.Account.Get(ctx)
	_, access := a.AccessInto(ctx, profile.MustParse("other"), account.AccessSession{UID: "uid", AccessToken: "test"})
	logout := a.SignOut(ctx, name, false)
	for action, err := range map[string]error{"read": read, "access": access, "logout": logout} {
		if err == nil || !strings.Contains(err.Error(), "restricted Proton profile") {
			t.Errorf("%s: %v", action, err)
		}
	}
	if saved, err := session.Load(name); err != nil || saved == nil {
		t.Fatalf("failed revocation discarded the session: %v", err)
	}
}
