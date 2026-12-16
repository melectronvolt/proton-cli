//go:build restricted

package cli

import (
	accountcmd "github.com/roman-16/proton-cli/internal/cli/account"
	"github.com/spf13/cobra"
)

func newRoot() *cobra.Command { return assembleRoot(accountcmd.Session(), nil) }
