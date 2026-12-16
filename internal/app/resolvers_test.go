package app

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/roman-16/proton-cli/internal/errs"
	"github.com/roman-16/proton-cli/internal/proton"
	"github.com/roman-16/proton-cli/internal/ui"
)

// Ce faux serveur ne fait aucun appel réseau. Il réclame le mot de passe
// supplémentaire dès la première requête, comme un coffre verrouillé.
type passChallenge struct{ requests int }

func (p *passChallenge) RoundTrip(req *http.Request) (*http.Response, error) {
	p.requests++
	if p.requests != 1 {
		return nil, errors.New("unexpected additional request")
	}
	const body = `{"Code":9108,"Details":{"MissingScopes":["pass"]}}`
	return &http.Response{StatusCode: http.StatusForbidden, Request: req,
		Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
}

func TestRestrictedNoExtraPassword(t *testing.T) {
	server := &passChallenge{}
	api := proton.NewSession(proton.Options{HTTPClient: &http.Client{Transport: server}})
	api.SetTokens("test", "test", "test")
	in := strings.NewReader("unrelated input\n")
	u := ui.New(ui.Options{Format: ui.FormatText, NoInput: true, In: in, Out: io.Discard, Err: io.Discard})
	a := App{API: api, Creds: newCredentials(u, "")}
	a.installScopeResolver()
	if err := a.unlockPass(t.Context()); err != nil || server.requests != 0 {
		t.Fatalf("login must not contact Pass: %v, %d requests", err, server.requests)
	}
	remaining := in.Len()
	_, err := api.Do(t.Context(), proton.Request{Method: http.MethodGet, Path: "/pass/v1/share"})
	var exit errs.ExitCoder
	if !errors.As(err, &exit) || exit.ExitCode() != 2 || !strings.Contains(err.Error(), "extra password") {
		t.Fatalf("missing extra password: %v", err)
	}
	if server.requests != 1 || in.Len() != remaining {
		t.Fatal("unexpected retry or stdin read")
	}
}
