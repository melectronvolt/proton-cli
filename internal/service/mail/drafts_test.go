package mail

import (
	"context"
	"errors"
	"github.com/roman-16/proton-cli/internal/proton"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/roman-16/proton-cli/internal/account/keys"
	"github.com/roman-16/proton-cli/internal/errs"
)

func TestDraftPayloadCarriesTheSenderIdentity(t *testing.T) {
	c := Content{
		From: &Sender{Address: keys.Address{
			ID: "addr-1", Email: "jane@proton.me", DisplayName: "Jane Roe",
		}},
		To:      ParseRecipients([]string{"bob@example.com"}),
		CC:      ParseRecipients([]string{"cc@example.com"}),
		Subject: "Hi",
	}
	msg := draftPayload(c, "-----BEGIN PGP MESSAGE-----")

	sender, ok := msg["Sender"].(map[string]string)
	if !ok {
		t.Fatalf("Sender is %T, want map[string]string", msg["Sender"])
	}
	if sender["Address"] != "jane@proton.me" || sender["Name"] != "Jane Roe" {
		t.Errorf("Sender = %v, want the address paired with its display name", sender)
	}
	if msg["AddressID"] != "addr-1" {
		t.Errorf("AddressID = %v, want addr-1", msg["AddressID"])
	}
	if msg["Subject"] != "Hi" || msg["MIMEType"] != mimeTypePlain {
		t.Errorf("Subject/MIMEType = %v/%v", msg["Subject"], msg["MIMEType"])
	}
	if len(msg["ToList"].([]map[string]string)) != 1 {
		t.Errorf("ToList = %v", msg["ToList"])
	}
	if len(msg["BCCList"].([]map[string]string)) != 0 {
		t.Errorf("BCCList should be present but empty, got %v", msg["BCCList"])
	}
}

func TestDraftPayloadFallsBackToTheAddressForTheName(t *testing.T) {
	c := Content{From: &Sender{Address: keys.Address{Email: "jane@proton.me"}}, HTML: true}
	msg := draftPayload(c, "")
	if got := msg["Sender"].(map[string]string)["Name"]; got != "jane@proton.me" {
		t.Errorf("Sender name = %q, want the address", got)
	}
	if msg["MIMEType"] != mimeTypeHTML {
		t.Errorf("MIMEType = %v, want %s", msg["MIMEType"], mimeTypeHTML)
	}
}

func TestNormalizeContentIDStripsBrackets(t *testing.T) {
	for in, want := range map[string]string{
		"<abc@proton.me>": "abc@proton.me",
		"abc@proton.me":   "abc@proton.me",
		"":                "",
	} {
		if got := normalizeContentID(in); got != want {
			t.Errorf("normalizeContentID(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCarriedAttachmentCarriesIdentityAndKeyOnly(t *testing.T) {
	got := carriedFrom(&rawMessage{Attachments: []rawAttachment{
		{ID: "att-1", Name: "report.pdf", KeyPackets: "cGFja2V0", MIMEType: "application/pdf", Size: 99},
	}})
	if len(got) != 1 {
		t.Fatalf("got %d carried attachments", len(got))
	}
	if got[0].ID != "att-1" || got[0].Name != "report.pdf" || got[0].KeyPackets != "cGFja2V0" {
		t.Errorf("carried = %+v", got[0])
	}
}

func TestDraftAttachmentListExposesInlineState(t *testing.T) {
	d := &Draft{Attachments: []*draftAttachment{
		{ID: "a1", Name: "logo.png", Size: 10, MIMEType: "image/png", ContentID: "cid1"},
		{ID: "a2", Name: "report.pdf", Size: 20, MIMEType: "application/pdf"},
	}}
	got := d.AttachmentList()
	if len(got) != 2 {
		t.Fatalf("got %d attachments", len(got))
	}
	if !got[0].Inline || got[1].Inline {
		t.Errorf("inline flags = %v / %v", got[0].Inline, got[1].Inline)
	}
	if got[1].Name != "report.pdf" || got[1].Size != 20 {
		t.Errorf("attachment = %+v", got[1])
	}
}

func TestAFullIDResolvesAsADraftOnlyWhenItIsOne(t *testing.T) {
	draft := strings.Repeat("d", 86) + "=="
	sent := strings.Repeat("s", 86) + "=="
	s := New(answers{
		"GET /mail/v4/messages/" + draft: `{"Message":{"ID":"` + draft + `","LabelIDs":["1","5","8"]}}`,
		"GET /mail/v4/messages/" + sent:  `{"Message":{"ID":"` + sent + `","LabelIDs":["2","5","7"]}}`,
	}, testKeys(nil))
	if got, err := s.ResolveDraft(context.Background(), draft); err != nil || got != draft {
		t.Errorf("a draft resolved to %q, %v", got, err)
	}
	_, err := s.ResolveDraft(context.Background(), sent)
	var missing *errs.NotFound
	if !errors.As(err, &missing) || missing.Kind != "draft" {
		t.Errorf("a sent message resolved as a draft: %v", err)
	}
	_, err = s.ResolveScheduled(context.Background(), draft)
	if !errors.As(err, &missing) || missing.Kind != "scheduled message" {
		t.Errorf("a draft resolved as a scheduled message: %v", err)
	}
}

func TestIncompleteDraftCannotBeSent(t *testing.T) {
	d := Draft{ID: "draft", Content: Content{From: &Sender{}, To: ParseRecipients([]string{"guest@example.org"}), Body: "A\nB"}}
	if err := d.CheckSend(); err != nil {
		t.Fatal(err)
	}
	d.Content.Subject = "A\r\nB"
	if err := d.CheckSend(); err == nil {
		t.Error("multi-line subject")
	}
	d.Content.Subject = ""
	d.Content.CC = []Recipient{{Address: "a@example.org\nb@example.org"}}
	if err := d.CheckSend(); err == nil {
		t.Error("multi-line address")
	}
	d.Content.CC = nil
	d.Attachments = []*draftAttachment{{ID: "attachment"}}
	if err := d.CheckSend(); err == nil {
		t.Error("missing attachment key")
	}
}

func TestDeliveryNeedsAnExplicitAcknowledgement(t *testing.T) {
	ring, _ := testKeyRing(t, "Example", "sender@example.org")
	c := Content{From: &Sender{Address: keys.Address{Email: "sender@example.org"}, Keys: keys.Rings{Read: ring, Write: ring}}, Body: "sample", To: ParseRecipients([]string{"a@example.org"})}
	for _, answer := range []string{`{"Code":1000}`, `{"Code":2001}`, `{}`, `incomplete`, "disconnect"} {
		var posted, deleted atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body := `{"Code":1000}`
			switch r.Method + " " + r.URL.Path {
			case "POST /mail/v4/messages":
				body = `{"Code":1000,"Message":{"ID":"draft"}}`
			case "POST /mail/v4/messages/draft":
				posted.Add(1)
				if answer == "disconnect" {
					panic(http.ErrAbortHandler)
				}
				body = answer
			case "PUT /mail/v4/messages/delete":
				deleted.Add(1)
			}
			_, _ = io.WriteString(w, body)
		}))
		svc := New(proton.New(proton.Options{BaseURL: server.URL}), testKeys(&keys.Unlocked{}))
		_, err := svc.Send(t.Context(), c, Delivery{})
		server.Close()
		if posted.Load() != 1 || deleted.Load() != 0 || (err == nil) != (answer == `{"Code":1000}`) {
			t.Errorf("answer %q: sent=%d deleted=%d err=%v", answer, posted.Load(), deleted.Load(), err)
		}
	}
}
