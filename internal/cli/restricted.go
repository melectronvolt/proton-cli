package cli

import (
	"os"

	"github.com/roman-16/proton-cli/internal/cli/kit"
	"github.com/roman-16/proton-cli/internal/errs"
	"github.com/spf13/cobra"
)

// Vérifier la commande avant de lire la configuration ou d'ouvrir la session.
// Un fichier de réglages ne peut donc pas valider une écriture à notre place.
func (g *globalFlags) checkRestricted(cmd *cobra.Command) error {
	if os.Getenv("PROTON_API_URL") != "" {
		return errs.Problemf("Unset PROTON_API_URL to use the restricted build.").Exit(6)
	}
	if g.yes && g.dryRun {
		return errs.Problemf("Choose either --yes or --dry-run.").Exit(6)
	}
	if cmd.CommandPath() == kit.Program+" account login" {
		qr, _ := cmd.Flags().GetBool("qr")
		if !qr {
			return errs.Problemf("Use proton account login --qr in a private terminal.").Exit(6)
		}
		return nil
	}
	switch cmd.Name() {
	case "list", "get", "count", "watch", "generate", "totp":
		// Seul le suivi des index écrit sur le disque.
		if !kit.Mutating[cmd.Name()] && cmd.CommandPath() != kit.Program+" index watch" {
			return nil
		}
	}
	if !g.yes && !g.dryRun {
		return errs.Problemf("This operation needs explicit approval with --yes.").Exit(6)
	}
	return nil
}
