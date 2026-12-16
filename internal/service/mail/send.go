package mail

import (
	"context"
	"fmt"

	"github.com/roman-16/proton-cli/internal/proton"
)

// Le brouillon temporaire peut être retiré tant qu'aucun envoi n'a été tenté.
// Après la requête, une coupure ne permet plus de savoir si le message est parti.
func (s *Service) Send(ctx context.Context, c Content, del Delivery) (string, error) {
	if !c.HasRecipients() {
		return "", fmt.Errorf("at least one recipient is required")
	}
	d, err := s.DraftCreate(ctx, c)
	if err != nil {
		return "", err
	}
	if err := s.sendDraft(ctx, d, del, true); err != nil {
		return "", err
	}
	return d.ID, nil
}

// SendDraft delivers an existing draft. Each recipient is planned once, from
// what the address is, what its contact says and what the account says, and
// then gets the package for the body their plan calls for.
func (s *Service) SendDraft(ctx context.Context, d *Draft, del Delivery) error {
	return s.sendDraft(ctx, d, del, false)
}

func (d *Draft) CheckSend() error {
	if d.ID == "" || d.Content.From == nil || !d.Content.HasRecipients() {
		return fmt.Errorf("the draft needs an ID, a sender and at least one recipient")
	}
	for _, a := range d.Attachments {
		if a == nil || a.ID == "" || a.SessionKey == nil {
			return fmt.Errorf("the draft contains an unreadable attachment")
		}
	}
	return d.Content.CheckHeaders()
}

func (s *Service) sendDraft(ctx context.Context, d *Draft, del Delivery, temporary bool) (err error) {
	defer func() {
		if err != nil && temporary {
			s.discard(ctx, d.ID)
		}
	}()
	if err := d.CheckSend(); err != nil {
		return err
	}
	c := d.Content

	plans, hasEO, err := s.planRecipients(ctx, c, del)
	if err != nil {
		return err
	}

	var eoModulus proton.Modulus
	if hasEO {
		if eoModulus, err = proton.FetchModulus(ctx, s.C); err != nil {
			return err
		}
	}

	packages, err := s.buildPackages(ctx, c, del, d.Attachments, plans, eoModulus)
	if err != nil {
		return err
	}

	body := map[string]any{"ExpirationTime": nil, "AutoSaveContacts": 0, "Packages": packages}
	if del.At > 0 {
		body["DeliveryTime"] = del.At
	}
	expiresIn := del.ExpiresInSeconds
	if expiresIn == 0 && hasEO {
		expiresIn = defaultEOExpirationSeconds
	}
	if expiresIn > 0 {
		body["ExpiresIn"] = expiresIn
	}
	temporary = false
	var answer struct{ Code int }
	err = s.C.Decode(ctx, proton.Request{Method: "POST", Path: "/mail/v4/messages/" + d.ID, Body: body}, &answer)
	if err == nil && !proton.Succeeded(answer.Code) {
		err = fmt.Errorf("missing success code")
	}
	if err != nil {
		return fmt.Errorf("delivery not confirmed. Check Sent, Scheduled and Drafts before retrying: %w", err)
	}
	return nil
}
