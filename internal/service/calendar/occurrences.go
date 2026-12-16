package calendar

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/roman-16/proton-cli/internal/errs"
	"github.com/roman-16/proton-cli/internal/ical"
	"github.com/roman-16/proton-cli/internal/proton"
)

type EventPatch struct {
	Title       *string
	Location    *string
	Description *string
	Start       *ical.DateTime
	Duration    *time.Duration
	AllDay      *bool
	RRule       *string
	Reminders   *[]string
	Status      *string
	Color       *string
	Meet        *bool
}

func (p EventPatch) TouchesTimes() bool {
	return p.Start != nil || p.Duration != nil || p.AllDay != nil
}

func (p EventPatch) breaks() bool { return p.TouchesTimes() || p.RRule != nil }

func (p EventPatch) Lands(start ical.DateTime) (ical.DateTime, error) {
	allDay := start.AllDay && (p.Start == nil || p.Start.AllDay)
	if p.AllDay != nil {
		allDay = *p.AllDay
	}
	switch {
	case p.Start == nil && !allDay:
		return start, nil
	case p.Start == nil:
		return ical.Day(start.Wall()), nil
	case allDay:
		return ical.Day(p.Start.Wall()), nil
	case p.Start.AllDay:
		// Changer seulement le jour conserve l'heure locale. Vérifier
		// qu'elle existe une seule fois après le changement d'heure.
		text := p.Start.Time.Format(time.DateOnly) + start.Wall().Format("T15:04:05")
		moved, err := ical.ParseTime(text, start.Location())
		if err != nil {
			return ical.DateTime{}, errs.Problemf("%v", err)
		}
		return moved.Anchored(start.TZID), nil
	default:
		return *p.Start, nil
	}
}

func (p EventPatch) apply(v ical.VEvent) (ical.VEvent, error) {
	if p.Title != nil {
		v.Summary = *p.Title
	}
	if p.Location != nil {
		v.Location = *p.Location
	}
	if p.Status != nil {
		v.Status = *p.Status
	}
	if p.Description != nil {
		v = v.WithDescription(*p.Description)
	}
	if p.RRule != nil {
		v.RRule = *p.RRule
	}
	if !p.TouchesTimes() {
		return v, nil
	}
	start, end := v.Span()
	moved, err := p.Lands(start)
	if err != nil {
		return v, err
	}
	dur := end.Time.Sub(start.Time)
	if p.Duration != nil {
		dur = *p.Duration
	}
	return withTimes(v, moved, dur), nil
}

func withTimes(v ical.VEvent, start ical.DateTime, dur time.Duration) ical.VEvent {
	if start.AllDay {
		last := ical.Day(start.Time.Add(dur))
		if !last.Time.After(start.Time) {
			last = ical.Day(start.Time.AddDate(0, 0, 1))
		}
		v.Start, v.End = start, last
		return v
	}
	v.Start, v.End = start, ical.Timed(start.Time.Add(dur), start.TZID)
	return v
}

func (p EventPatch) reminders(raw rawEvent) ([]map[string]any, error) {
	if p.Reminders == nil {
		return raw.notifications(), nil
	}
	return buildReminders(*p.Reminders)
}

func (p EventPatch) color(raw rawEvent) *string {
	if p.Color == nil {
		return raw.Color
	}
	return optionalColor(*p.Color)
}

type series struct {
	master    stored
	overrides []stored
}

func (c series) overrideAt(at ical.DateTime) *stored {
	for i := range c.overrides {
		if c.overrides[i].model.RecurrenceID.Equal(at) {
			return &c.overrides[i]
		}
	}
	return nil
}

func (c series) idsFrom(at ical.DateTime) []string {
	var out []string
	for _, o := range c.overrides {
		if !o.model.RecurrenceID.Time.Before(at.Time) {
			out = append(out, o.raw.ID)
		}
	}
	return out
}

func (c series) allOverrideIDs() []string {
	out := make([]string, 0, len(c.overrides))
	for _, o := range c.overrides {
		out = append(out, o.raw.ID)
	}
	return out
}

func (s *Service) loadSeries(ctx context.Context, ck *calKeys, calendarID string, master stored) (series, error) {
	raws, err := s.eventsByUID(ctx, master.raw.UID)
	if err != nil {
		return series{}, err
	}

	out := series{master: master}
	for _, raw := range raws {
		if raw.ID == master.raw.ID || raw.CalendarID != calendarID {
			continue
		}
		e := s.decrypt(ctx, ck, raw)
		if err := e.changeError(); err != nil {
			return series{}, fmt.Errorf("read a series exception before changing it: %w", err)
		}
		if !e.model.IsOverride() {
			continue
		}
		out.overrides = append(out.overrides, e)
	}
	return out, nil
}

type occurrenceTarget struct {
	chain    series
	at       ical.DateTime
	instance ical.Occurrence
	override *stored
}

func (s *Service) resolveOccurrence(ctx context.Context, ck *calKeys, calendarID string, master stored, occurrence string) (occurrenceTarget, error) {
	if !master.model.Recurring() {
		return occurrenceTarget{}, errs.Problemf("%s is not a recurring event, so it has no occurrences.", master.raw.ID)
	}
	at, err := master.model.ParseOccurrence(occurrence)
	if err != nil {
		return occurrenceTarget{}, errs.Problemf("%v", err).
			Hint("occurrences are named by their start, as `events list` prints it")
	}
	instance, ok, err := master.model.OccurrenceAt(at)
	if err != nil {
		return occurrenceTarget{}, err
	}
	chain, err := s.loadSeries(ctx, ck, calendarID, master)
	if err != nil {
		return occurrenceTarget{}, err
	}
	override := chain.overrideAt(at)
	if !ok && override == nil {
		return occurrenceTarget{}, &errs.NotFound{Kind: "occurrence", Ref: occurrence}
	}
	return occurrenceTarget{chain: chain, at: at, instance: instance, override: override}, nil
}

func (t occurrenceTarget) row() Event {
	master := t.chain.master
	if t.override != nil {
		ev := t.override.row()
		ev.EventID = master.raw.ID
		ev.StoredID = t.override.raw.ID
		ev.Occurrence = t.at.String()
		ev.RRule = master.model.RRule
		ev.Number = t.instance.Number
		ev.addressed()
		return ev
	}
	return master.occurrenceRow(t.instance)
}

func (t occurrenceTarget) currentVEvent() ical.VEvent {
	if t.override != nil {
		return t.override.model
	}
	v := t.chain.master.model
	v.RRule = ""
	v.ExDates = nil
	v.RecurrenceID = nil
	v.Start = t.instance.Start
	v.End = t.instance.End
	return v
}

// Une séance déplacée garde sa date d'origine comme identifiant. La prendre
// pour modèle décalerait par erreur toutes les séances après la coupure.
func (t occurrenceTarget) future() ical.VEvent {
	t.override = nil
	return t.currentVEvent().AsFutureSeries(t.chain.master.model, t.at, t.instance.Number)
}

// Reach conserve le modèle, un échantillon et les dates des exceptions.
// Total reste nul pour une règle sans fin. Une séance annulée est décomptée.
type Reach struct {
	Base  ical.VEvent
	Rows  []Event
	Total *int
	dates []ical.DateTime
}

func (c series) changes(base ical.VEvent, from *ical.DateTime) Reach {
	dates := slices.Clone(base.ExDates)
	for _, o := range c.overrides {
		if at := *o.model.RecurrenceID; from == nil || !at.Time.Before(from.Time) {
			dates = append(dates, at)
		}
	}
	return Reach{Base: base, dates: dates}
}

// Même calcul pour l'aperçu et l'écriture. Parcourir la nouvelle règle
// une seule fois, jusqu'à la dernière exception au plus tard.
func (x Reach) lost(next ical.VEvent) (map[int64]ical.DateTime, error) {
	// Un changement de durée, de titre ou de visioconférence ne déplace
	// aucune séance. Ne jamais en profiter pour nettoyer les exceptions.
	old := x.Base
	if old.RRule == next.RRule && old.Start.Equal(next.Start) && old.Start.AllDay == next.Start.AllDay && old.Start.TZID == next.Start.TZID {
		return nil, nil
	}
	missing := make(map[int64]ical.DateTime, len(x.dates))
	var last time.Time
	for _, at := range x.dates {
		missing[at.Time.Unix()] = at
		if at.Time.After(last) {
			last = at.Time
		}
	}
	if next.Recurring() && len(missing) > 0 {
		next.ExDates = nil
		if err := next.Walk(func(occ ical.Occurrence) bool {
			key := occ.Start.Time.Unix()
			if missing[key].AllDay == occ.Start.AllDay {
				delete(missing, key)
			}
			return len(missing) > 0 && occ.Start.Time.Before(last)
		}); err != nil {
			return nil, err
		}
	}
	return missing, nil
}

// Removed donne les dates d'origine qui n'existeraient plus après l'édition.
func (x Reach) Removed(p EventPatch) ([]string, error) {
	next, err := p.apply(x.Base)
	if err != nil {
		return nil, err
	}
	missing, err := x.lost(next)
	if err != nil {
		return nil, err
	}
	var dates []string
	for _, at := range missing {
		dates = append(dates, at.String())
	}
	slices.Sort(dates)
	return dates, nil
}

func (s *Service) exceptions(ctx context.Context, ck *calKeys, c series, original ical.VEvent, updated *ical.VEvent, from *ical.DateTime, p EventPatch) ([]syncOp, error) {
	missing, err := c.changes(original, from).lost(*updated)
	if err != nil {
		return nil, err
	}
	removed := func(at ical.DateTime) bool { _, ok := missing[at.Time.Unix()]; return ok }
	updated.ExDates = slices.DeleteFunc(slices.Clone(updated.ExDates), removed)
	var ops []syncOp
	for _, o := range c.overrides {
		at := *o.model.RecurrenceID
		if from != nil && at.Time.Before(from.Time) {
			continue
		}
		if removed(at) {
			ops = append(ops, deleteOp(o.raw.ID))
			continue
		}
		v, changed := o.model, false
		if from != nil && at.Equal(*from) {
			v, err = p.apply(v)
			if err != nil {
				return nil, err
			}
		}
		if p.Meet != nil {
			v, changed = carryCall(v, *updated)
		}
		if from != nil {
			v, changed = v.AsOverride(*updated, at), true
		}
		if !changed && v.Sequence >= updated.Sequence {
			continue
		}
		v.Sequence = max(v.Sequence, updated.Sequence)
		body := o.rewrite(v)
		if from != nil {
			if err := s.relinkGuests(ctx, &body); err != nil {
				return nil, err
			}
		}
		op, err := ck.updateOp(o.raw.ID, body)
		if err != nil {
			return nil, err
		}
		ops = append(ops, op)
	}
	return ops, nil
}

// Le jeton d'un invité dépend de l'UID de la série. Conserver la réponse
// sous le nouveau jeton, dans la fiche chiffrée et dans la liste du serveur.
func (s *Service) relinkGuests(ctx context.Context, body *eventBody) error {
	guests := slices.Clone(body.model.Attendees)
	if len(guests) < len(body.attendeeList) {
		return errs.Problemf("Cannot transfer an exception without all its guests.")
	}
	canonical, err := s.canonicalEmails(ctx, emailsOf(body.model))
	if err != nil {
		return err
	}
	body.attendeeList = nil
	for i, a := range guests {
		token := attendeeToken(body.model.UID, canonical[a.Email])
		guests[i].Token = token
		body.attendeeList = append(body.attendeeList, map[string]any{"Token": token, "Status": answerOfPartstat(a.PartStat).code})
	}
	body.model.Attendees = guests
	return nil
}

func (s *Service) EventUpdate(ctx context.Context, calendarID, eventID string, p EventPatch) (*EventResult, error) {
	ck, err := s.unlockCalendar(ctx, calendarID)
	if err != nil {
		return nil, err
	}
	old, err := s.readMaster(ctx, ck, calendarID, eventID)
	if err != nil {
		return nil, err
	}
	updated, made, unchanged, err := s.applyPatch(ctx, ck, p, old.model, old.raw.IsOrganizer)
	if err != nil {
		return nil, err
	}
	saved := false
	defer func() {
		if !saved {
			s.giveBack(ctx, made)
		}
	}()

	updated.Sequence = ical.NextSequence(old.model, updated)
	var ops []syncOp
	changeCall := p.Meet != nil && !unchanged
	if old.model.Recurring() && (p.breaks() || changeCall) {
		chain, err := s.loadSeries(ctx, ck, calendarID, old)
		if err != nil {
			return nil, err
		}
		if !changeCall {
			p.Meet = nil
		}
		ops, err = s.exceptions(ctx, ck, chain, old.model, &updated, nil, p)
		if err != nil {
			return nil, err
		}
	}

	notifs, err := p.reminders(old.raw)
	if err != nil {
		return nil, err
	}
	body := old.rewrite(updated)
	body.notifications = notifs
	body.color = p.color(old.raw)
	if made == nil && p.Title != nil && *p.Title != old.model.Summary {
		body.meetTitle = s.retitle(ctx, ck, updated)
	}
	op, err := ck.updateOp(eventID, body)
	if err != nil {
		return nil, err
	}
	if _, err := s.sync(ctx, calendarID, ck.memberID, append(ops, op)); err != nil {
		return nil, err
	}
	saved = true
	if p.Meet != nil && !*p.Meet && !unchanged {
		s.endMeeting(ctx, ck, old.model)
	}
	res := &EventResult{ID: eventID, Call: gaveCall(updated, made), MeetUnchanged: unchanged}
	if res.Mail, err = s.changeMail(ctx, updated, old.model, p, nil); err != nil {
		return nil, err
	}
	return res, nil
}

func (s *Service) OccurrenceUpdate(ctx context.Context, calendarID, eventID, occurrence string, p EventPatch) (*EventResult, error) {
	ck, err := s.unlockCalendar(ctx, calendarID)
	if err != nil {
		return nil, err
	}
	master, err := s.readMaster(ctx, ck, calendarID, eventID)
	if err != nil {
		return nil, err
	}
	target, err := s.resolveOccurrence(ctx, ck, calendarID, master, occurrence)
	if err != nil {
		return nil, err
	}

	current := target.currentVEvent()
	updated, made, unchanged, err := s.applyPatch(ctx, ck, p, current, master.raw.IsOrganizer)
	if err != nil {
		return nil, err
	}
	saved := false
	defer func() {
		if !saved {
			s.giveBack(ctx, made)
		}
	}()
	updated = updated.AsOverride(master.model, target.at)
	// A replacement may never claim to be older than the series it belongs to, and
	// Proton refuses a sequence that goes backwards.
	updated.Sequence = max(ical.NextSequence(current, updated), master.model.Sequence)

	notifs, err := p.reminders(overrideRaw(target, master))
	if err != nil {
		return nil, err
	}
	body := eventBody{
		model:         updated,
		notifications: notifs,
		color:         p.color(overrideRaw(target, master)),
		isOrganizer:   master.raw.IsOrganizer,
	}

	var ops []syncOp
	var external []string
	if target.override != nil {
		body.keyPacket = target.override.raw.SharedKeyPacket
		body.calendarKeyPacket = target.override.raw.CalendarKeyPacket
		body.attendeeList = attendeeList(target.override.raw)
		op, err := ck.updateOp(target.override.raw.ID, body)
		if err != nil {
			return nil, err
		}
		ops = append(ops, op)
	} else {
		// Proton refuses a replacement whose series carries no sequence at all, so
		// the series is written back alongside it. This CLI always writes one, but
		// an event another client created may not have.
		parent, err := ck.updateOp(master.raw.ID, master.rewrite(master.model))
		if err != nil {
			return nil, err
		}
		if external, err = s.attachAttendees(ctx, &body, nil); err != nil {
			return nil, err
		}
		op, _, err := ck.createOp(body)
		if err != nil {
			return nil, err
		}
		ops = append(ops, parent, op)
	}

	if _, err := s.sync(ctx, calendarID, ck.memberID, ops); err != nil {
		return nil, err
	}
	saved = true
	res := &EventResult{ID: eventID, Call: gaveCall(updated, made), MeetUnchanged: unchanged}
	if res.Mail, err = s.changeMail(ctx, body.model, current, p, external); err != nil {
		return nil, err
	}
	return res, nil
}

func (s *Service) SeriesSplit(ctx context.Context, calendarID, eventID, occurrence string, p EventPatch) (*EventResult, error) {
	ck, err := s.unlockCalendar(ctx, calendarID)
	if err != nil {
		return nil, err
	}
	master, err := s.readMaster(ctx, ck, calendarID, eventID)
	if err != nil {
		return nil, err
	}
	target, err := s.resolveOccurrence(ctx, ck, calendarID, master, occurrence)
	if err != nil {
		return nil, err
	}
	truncated, ok := master.model.TruncateBefore(target.at, target.instance.Number)
	if !ok {
		return nil, errs.Problemf("This is the first occurrence, so there is nothing before it to keep.").
			Hint(fmt.Sprintf("update the whole series instead: drop the @%s from the reference", occurrence))
	}
	truncated.Sequence = master.model.Sequence + 1

	current := target.currentVEvent()
	future := target.future()
	remainder, made, unchanged, err := s.applyPatch(ctx, ck, p, future, master.raw.IsOrganizer)
	if err != nil {
		return nil, err
	}
	saved := false
	defer func() {
		if !saved {
			s.giveBack(ctx, made)
		}
	}()

	notifs, err := p.reminders(master.raw)
	if err != nil {
		return nil, err
	}
	if unchanged {
		p.Meet = nil
	}
	exceptions, err := s.exceptions(ctx, ck, target.chain, future, &remainder, &target.at, p)
	if err != nil {
		return nil, err
	}
	head, err := ck.updateOp(master.raw.ID, master.rewrite(truncated))
	if err != nil {
		return nil, err
	}
	tailBody := eventBody{
		model:         remainder,
		notifications: notifs,
		color:         p.color(master.raw),
		isOrganizer:   master.raw.IsOrganizer,
	}
	external, err := s.attachAttendees(ctx, &tailBody, nil)
	if err != nil {
		return nil, err
	}
	tail, _, err := ck.createOp(tailBody)
	if err != nil {
		return nil, err
	}

	ops := append([]syncOp{head, tail}, exceptions...)
	created, err := s.sync(ctx, calendarID, ck.memberID, ops)
	if err != nil {
		return nil, err
	}
	saved = true
	res := &EventResult{ID: eventID, Call: gaveCall(remainder, made), MeetUnchanged: unchanged}
	if res.Mail, err = s.changeMail(ctx, tailBody.model, current, p, external); err != nil {
		return nil, err
	}
	res.ID = created[1]
	return res, nil
}

func (s *Service) EventDelete(ctx context.Context, calendarID, eventID string) error {
	ck, err := s.unlockCalendar(ctx, calendarID)
	if err != nil {
		return err
	}
	e, err := s.readMaster(ctx, ck, calendarID, eventID)
	if err != nil {
		return err
	}
	ops := []syncOp{deleteOp(eventID)}
	if e.model.Recurring() {
		chain, err := s.loadSeries(ctx, ck, calendarID, e)
		if err != nil {
			return err
		}
		for _, id := range chain.allOverrideIDs() {
			ops = append(ops, deleteOp(id))
		}
	}
	_, err = s.sync(ctx, calendarID, ck.memberID, ops)
	return err
}

func (s *Service) OccurrenceDelete(ctx context.Context, calendarID, eventID, occurrence string) error {
	ck, err := s.unlockCalendar(ctx, calendarID)
	if err != nil {
		return err
	}
	master, err := s.readMaster(ctx, ck, calendarID, eventID)
	if err != nil {
		return err
	}
	target, err := s.resolveOccurrence(ctx, ck, calendarID, master, occurrence)
	if err != nil {
		return err
	}

	var ops []syncOp
	if target.override != nil {
		ops = append(ops, deleteOp(target.override.raw.ID))
	}
	if excluded, changed := master.model.ExcludeOccurrence(target.at); changed {
		op, err := ck.updateOp(master.raw.ID, master.rewrite(excluded))
		if err != nil {
			return err
		}
		ops = append(ops, op)
	}
	_, err = s.sync(ctx, calendarID, ck.memberID, ops)
	return err
}

func (s *Service) SeriesTruncate(ctx context.Context, calendarID, eventID, occurrence string) error {
	ck, err := s.unlockCalendar(ctx, calendarID)
	if err != nil {
		return err
	}
	master, err := s.readMaster(ctx, ck, calendarID, eventID)
	if err != nil {
		return err
	}
	target, err := s.resolveOccurrence(ctx, ck, calendarID, master, occurrence)
	if err != nil {
		return err
	}
	truncated, ok := master.model.TruncateBefore(target.at, target.instance.Number)
	if !ok {
		return errs.Problemf("This is the first occurrence, so ending the series here removes all of it.").
			Hint(fmt.Sprintf("delete the whole series instead: drop the @%s from the reference", occurrence))
	}

	ops := make([]syncOp, 0, len(target.chain.overrides)+1)
	for _, id := range target.chain.idsFrom(target.at) {
		ops = append(ops, deleteOp(id))
	}
	op, err := ck.updateOp(master.raw.ID, master.rewrite(truncated))
	if err != nil {
		return err
	}
	_, err = s.sync(ctx, calendarID, ck.memberID, append(ops, op))
	return err
}

func (s *Service) readMaster(ctx context.Context, ck *calKeys, calendarID, eventID string) (stored, error) {
	raw, err := s.rawEvent(ctx, calendarID, eventID)
	if err != nil {
		return stored{}, err
	}
	e := s.decrypt(ctx, ck, raw)
	if err := e.changeError(); err != nil {
		return stored{}, fmt.Errorf("read the event before changing it: %w", err)
	}
	return e, nil
}

func overrideRaw(t occurrenceTarget, master stored) rawEvent {
	if t.override != nil {
		return t.override.raw
	}
	return master.raw
}

func (e stored) rewrite(model ical.VEvent) eventBody {
	return eventBody{
		model:             model,
		notifications:     e.raw.notifications(),
		color:             e.raw.Color,
		isOrganizer:       e.raw.IsOrganizer,
		keyPacket:         e.raw.SharedKeyPacket,
		calendarKeyPacket: e.raw.CalendarKeyPacket,
		attendeeList:      attendeeList(e.raw),
	}
}

func attendeeList(raw rawEvent) []map[string]any {
	if len(raw.AttendeesInfo.Attendees) == 0 {
		return nil
	}
	out := make([]map[string]any, 0, len(raw.AttendeesInfo.Attendees))
	for _, a := range raw.AttendeesInfo.Attendees {
		out = append(out, map[string]any{"Token": a.Token, "Status": a.Status})
	}
	return out
}

func emailsOf(v ical.VEvent) []string {
	out := make([]string, 0, len(v.Attendees))
	for _, a := range v.Attendees {
		out = append(out, a.Email)
	}
	return out
}

func (s *Service) changeMail(ctx context.Context, updated, old ical.VEvent, p EventPatch, external []string) (*Mail, error) {
	rescheduled := p.breaks() && updated.Sequence > old.Sequence
	if len(updated.Attendees) == 0 || (!rescheduled && callOf(updated) == callOf(old)) {
		return nil, nil
	}
	if external == nil {
		var err error
		if external, err = s.externalAttendees(ctx, emailsOf(updated)); err != nil {
			return nil, err
		}
	}
	if len(external) == 0 {
		return nil, nil
	}
	return updateMail(updated, external), nil
}

func (s *Service) externalAttendees(ctx context.Context, emails []string) ([]string, error) {
	var out []string
	for _, email := range emails {
		var r struct {
			Address struct {
				Keys []struct{ PublicKey string }
			}
		}
		if err := s.C.Decode(ctx, proton.Request{
			Method: "GET", Path: "/core/v4/keys/all", Query: proton.Query("Email", email),
		}, &r); err != nil {
			return nil, err
		}
		if len(r.Address.Keys) == 0 {
			out = append(out, email)
		}
	}
	return out, nil
}

func callOf(v ical.VEvent) ical.Call {
	call, _ := v.Call()
	return call
}
