//go:build restricted

package cli

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/roman-16/proton-cli/internal/cli/kit"
	"github.com/spf13/cobra"
)

func TestRestrictedSurface(t *testing.T) {
	root := newRoot()
	names := func(c *cobra.Command) []string {
		var out []string
		for _, cmd := range c.Commands() {
			out = append(out, cmd.Name())
		}
		slices.Sort(out)
		return out
	}
	if got := strings.Join(names(root), " "); got != "account calendar contacts drive help index mail meet pass" {
		t.Errorf("unexpected command groups %q", got)
	}
	a, _, err := root.Find([]string{"account"})
	if err != nil || strings.Join(names(a), " ") != "get login logout" {
		t.Fatal("unexpected account actions")
	}
	if root.PersistentFlags().Lookup("api-url") != nil {
		t.Fatal("configurable API")
	}
	var visit func(*cobra.Command)
	visit = func(c *cobra.Command) {
		if c.Flags().Lookup("extra-password-file") != nil && !strings.HasPrefix(c.CommandPath(), "proton pass ") {
			t.Errorf("Pass credential on %s", c.CommandPath())
		}
		for _, sub := range c.Commands() {
			visit(sub)
		}
		if c.HasSubCommands() || c.Name() == "login" {
			return
		}
		var g globalFlags
		if kit.Mutating[c.Name()] && g.checkRestricted(c) == nil {
			t.Errorf("unguarded %s", c.CommandPath())
		}
	}
	visit(root)
	// La surveillance des index modifie la copie locale à chaque sondage.
	t.Setenv("PROTON_API_URL", "")
	watch, _, err := root.Find([]string{"index", "watch"})
	if err != nil || (&globalFlags{}).checkRestricted(watch) == nil {
		t.Fatal("index watch can write without approval")
	}
	for _, g := range []globalFlags{{dryRun: true}, {yes: true}} {
		if err := g.checkRestricted(watch); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRestrictedRefusals(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("PROTON_API_URL", "")
	for _, args := range []string{
		"pass items delete example", "pass export", "account export --yes", "account keys list",
		"api GET /pass/v1", "update --yes", "upgrade --yes", "self-update --yes",
		"account login --extra-password-file -", "account login", "mail messages send",
		"contacts delete unknown", "drive items download /file", "account logout",
		"mail messages send --yes --dry-run", "account get --api-url https://example.invalid",
	} {
		r := newRoot()
		r.SetArgs(strings.Fields(args))
		var out bytes.Buffer
		r.SetOut(&out)
		r.SetErr(&out)
		err := unknownSubcommand(newRoot(), strings.Fields(args))
		if err == nil {
			err = r.Execute()
		}
		if err == nil || strings.Contains(err.Error(), "not signed in") {
			t.Errorf("expected a refusal before session access for %q, got %v", args, err)
		}
	}
	t.Setenv("PROTON_API_URL", "https://example.invalid")
	if err := (&globalFlags{}).checkRestricted(&cobra.Command{Use: "get"}); err == nil {
		t.Fatal("environment override accepted")
	}
}
