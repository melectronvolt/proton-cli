//go:build !restricted

package cli

import (
	apicmd "github.com/roman-16/proton-cli/internal/cli/api"
	"github.com/roman-16/proton-cli/internal/cli/kit"
	passcmd "github.com/roman-16/proton-cli/internal/cli/pass"
	selfcmd "github.com/roman-16/proton-cli/internal/cli/self"
	"github.com/spf13/cobra"
)

func addOptionalCommands(root *cobra.Command, add func(string, ...*cobra.Command)) {
	add(kit.GroupApps, passcmd.New())
	add(kit.GroupAccount, apicmd.New())
	add(kit.GroupSelf, selfcmd.ChangelogCmd(), selfcmd.ReportCmd(version), selfcmd.UpdateCmd(version),
		selfcmd.UninstallCmd(), selfcmd.VersionCmd(version), completionCmd(root), skillCmd(root, version))
}
