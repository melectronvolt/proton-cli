package mail

import (
	"bytes"
	"io"
	"path/filepath"
	"testing"

	"github.com/roman-16/proton-cli/internal/app"
	"github.com/roman-16/proton-cli/internal/cli/kit"
	"github.com/roman-16/proton-cli/internal/localfile"
	mailsvc "github.com/roman-16/proton-cli/internal/service/mail"
	"github.com/roman-16/proton-cli/internal/ui"
	"github.com/spf13/cobra"
)

func TestAttachmentPreviewNeverDownloadsOrWrites(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file.txt")
	for _, target := range []string{path, "-"} {
		var output bytes.Buffer
		var dest kit.Destination
		cmd := &cobra.Command{}
		dest.Register(cmd)
		if err := cmd.ParseFlags([]string{"--dest", target}); err != nil {
			t.Fatal(err)
		}
		c := &kit.Invocation{Cmd: cmd, Ctx: t.Context(), Args: []string{"message", "file.txt"}, App: &app.App{DryRun: true, UI: ui.New(ui.Options{Format: ui.FormatText, Out: &output, Err: io.Discard})}}
		c.AuthorisedByALink()
		list := []mailsvc.Attachment{{Name: "file.txt", ID: "one"}}
		err := downloadAttachments(c, &dest, "in that message", list, func(mailsvc.Attachment) ([]byte, string, error) {
			t.Fatal("read the attachment in preview")
			return nil, "", nil
		})
		if err != nil || localfile.Exists(path) || output.Len() != 0 {
			t.Errorf("preview of %q wrote data or failed: %v", target, err)
		}
	}
}
