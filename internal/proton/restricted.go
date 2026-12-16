package proton

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
)

// Apply the policy to each HTTP exchange, including retries and redirects.
// Drive's separate block client uses storage tokens, never the API session.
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
	// URL.Path is already unescaped once. Reject ambiguous second decodings,
	// encoded delimiters and dot components before considering the API family.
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
	case "account", "auth", "calendar", "contacts", "core", "domains", "drive", "importer", "kt", "mail", "meet":
		return true
	}
	return false
}
