//go:build restricted

package account

import "github.com/spf13/cobra"

// New deliberately leaves out account-wide exports, keys and administration.
func New() *cobra.Command {
	c := &cobra.Command{Use: "account", Short: "Check your account and manage this session"}
	c.AddCommand(getCmd(), loginCmd(), logoutCmd())
	return c
}
