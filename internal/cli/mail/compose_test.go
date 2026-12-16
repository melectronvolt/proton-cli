package mail

import (
	"bytes"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/roman-16/proton-cli/internal/app"
	"github.com/roman-16/proton-cli/internal/cli/kit"
	mailsvc "github.com/roman-16/proton-cli/internal/service/mail"
	"github.com/roman-16/proton-cli/internal/ui"
)

func TestPreviewShowsTheEnvelopeOnly(t *testing.T) {
	var out bytes.Buffer
	c := &kit.Invocation{Ctx: t.Context(), App: &app.App{DryRun: true, UI: ui.New(ui.Options{Format: ui.FormatJSON, Out: &out, Err: io.Discard})}}
	c.AuthorisedByALink()
	content := mailsvc.Content{To: mailsvc.ParseRecipients([]string{"to@example.org"}), CC: mailsvc.ParseRecipients([]string{"copy@example.org"}), BCC: mailsvc.ParseRecipients([]string{"hidden@example.org"}), Body: "sample-body", Attach: []mailsvc.LocalAttachment{{Filename: "sample-name"}}}
	if err := deliver(c, content, mailsvc.Delivery{EOPassword: "sample-password"}, time.Unix(1, 0)); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"to@example.org", "copy@example.org", "hidden@example.org", "attachments", "delivery_time"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %s", want)
		}
	}
	if strings.Contains(out.String(), "sample-") {
		t.Error("exposed message content")
	}
	if got := deliverySpec(content, time.Time{}, 1, false); got.Extra != nil || strings.Contains(got.Detail, "@") {
		t.Error("exposed addresses outside the preview")
	}
}
