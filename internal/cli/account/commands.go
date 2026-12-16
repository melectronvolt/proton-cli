//go:build !restricted

package account

import "github.com/spf13/cobra"

func New() *cobra.Command {
	c := &cobra.Command{
		Use:   "account",
		Short: "Your Proton account, its settings and your session",
	}
	c.AddCommand(breachesCmd(), deleteCmd(), exportCmd(), getCmd(), keysCmd(), loginCmd(), logoutCmd(),
		profilesCmd(), securityLogCmd(), sessionsCmd(), settingsCmd())
	return c
}
