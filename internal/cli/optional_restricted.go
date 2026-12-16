//go:build restricted

package cli

import "github.com/spf13/cobra"

func addOptionalCommands(_ *cobra.Command, _ func(string, ...*cobra.Command)) {}
