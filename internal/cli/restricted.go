package cli

import (
	"os"

	"github.com/roman-16/proton-cli/internal/cli/kit"
	"github.com/roman-16/proton-cli/internal/errs"
	"github.com/spf13/cobra"
)

// This check runs before config, session reads and network access. No config
// file, confirmation policy or shell flag can enable omitted command trees.
func (g *globalFlags) checkRestricted(cmd *cobra.Command) error {
	if os.Getenv("PROTON_API_URL") != "" {
		return errs.Problemf("Unset PROTON_API_URL to use the restricted build.").Exit(6)
	}
	if g.yes && g.dryRun {
		return errs.Problemf("Choose either --yes or --dry-run.").Exit(6)
	}
	if cmd.CommandPath() == "proton account login" {
		qr, _ := cmd.Flags().GetBool("qr")
		if !qr {
			return errs.Problemf("Use proton account login --qr in a private terminal.").Exit(6)
		}
		return nil
	}
	switch cmd.Name() {
	case "list", "get", "count", "watch":
		if !kit.Mutating[cmd.Name()] {
			return nil
		}
	}
	if !g.yes && !g.dryRun {
		return errs.Problemf("This operation needs explicit approval with --yes.").Exit(6)
	}
	return nil
}
