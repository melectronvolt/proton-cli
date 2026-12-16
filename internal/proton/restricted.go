package proton

import (
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/roman-16/proton-cli/internal/buildmode"
)

// NewSession construit les clients de l'application, y compris à la déconnexion.
// Les tests du protocole peuvent utiliser New avec leur serveur local isolé.
func NewSession(opts Options) *Client {
	c := New(opts)
	if buildmode.Restricted {
		c.hc.Transport = sessionTransport{next: c.hc.Transport}
	}
	return c
}

// Le filtre vérifie chaque envoi, y compris après une redirection. Drive
// utilise un autre client pour les blocs, sans la session de l'API.
type sessionTransport struct{ next http.RoundTripper }

var errRestricted = errors.New("request outside the restricted Proton profile")

func (t sessionTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if !allowedAPI(req.URL) || (req.Host != "" && req.Host != req.URL.Host) {
		return nil, errRestricted
	}
	next := t.next
	if next == nil {
		next = http.DefaultTransport
	}
	return next.RoundTrip(req)
}

func allowedAPI(u *url.URL) bool {
	if u.Scheme != "https" || u.User != nil || u.Opaque != "" {
		return false
	}
	switch u.Host {
	case "mail.proton.me", "account.proton.me", "meet.proton.me":
	default:
		return false
	}
	// Path est déjà décodé une fois. Refuser les chemins dont un second
	// décodage ou un nettoyage pourrait modifier la destination.
	escaped := strings.ToLower(u.EscapedPath())
	if strings.ContainsAny(u.Path, "%\\?#\x00") || strings.Contains(escaped, "%2f") {
		return false
	}
	rest, ok := strings.CutPrefix(u.Path, "/api/")
	if !ok {
		return false
	}
	for _, component := range strings.Split(rest, "/") {
		if component == "." || component == ".." {
			return false
		}
	}
	family, _, _ := strings.Cut(rest, "/")
	switch family {
	case "account", "auth", "calendar", "contacts", "core", "domains", "drive", "importer", "kt", "mail", "meet", "pass":
		return true
	}
	return false
}
