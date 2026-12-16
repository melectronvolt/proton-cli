//go:build !restricted

package cli

import (
	apicmd "github.com/roman-16/proton-cli/internal/cli/api"
	"github.com/spf13/cobra"
)

func newRoot() *cobra.Command { return standardRoot(apicmd.New()) }
