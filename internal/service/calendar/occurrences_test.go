package calendar

import (
	"testing"
	"time"

	"github.com/roman-16/proton-cli/internal/ical"
)

func mustApply(t *testing.T, p EventPatch, v ical.VEvent) ical.VEvent {
	t.Helper()
	result, err := p.apply(v)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func atVienna(t *testing.T, month, day, hour int) time.Time {
	t.Helper()
	loc, err := time.LoadLocation("Europe/Vienna")
	if err != nil {
		t.Skipf("Europe/Vienna is not available: %v", err)
	}
	return time.Date(2026, time.Month(month), day, hour, 0, 0, 0, loc)
}

// readingIn fixes the zone a test reads occurrence references in.
func readingIn(t *testing.T, loc *time.Location) {
	t.Helper()
	saved := time.Local
	time.Local = loc
	t.Cleanup(func() { time.Local = saved })
}

// seriesStored builds the weekly series the window tests expand, read from the
// zone it is anchored to.
//
// The reading matters as much as the series. An occurrence reference is the local
// reading of an instant, so a test that writes one as a literal is writing it as
// read from somewhere; left to the machine, that somewhere is whoever runs the
// test.
func seriesStored(t *testing.T, rule string) stored {
	t.Helper()
	start := atVienna(t, 4, 6, 9)
	readingIn(t, start.Location())
	return stored{
		raw: rawEvent{ID: "master", CalendarID: "cal1", UID: "uid-1"},
		model: ical.VEvent{
			UID:     "uid-1",
			Summary: "Standup",
			Start:   ical.Timed(start, "Europe/Vienna"),
			End:     ical.Timed(start.Add(15*time.Minute), "Europe/Vienna"),
			RRule:   rule,
		},
	}
}

// allDayStored is a one-off whole-day event written the way a client that leaves out
// the end writes it, which is one of the shapes a real calendar holds.
func allDayStored(id string, day time.Time) stored {
	return stored{
		raw: rawEvent{ID: id, CalendarID: "cal1", UID: "uid-" + id, FullDay: 1},
		model: ical.VEvent{
			UID:     "uid-" + id,
			Summary: "Public holiday",
			Start:   ical.Day(day),
		},
	}
}

// unreadableStored is an event whose content this account cannot open, leaving only
// the times Proton keeps beside it.
func unreadableStored(at time.Time) stored {
	return stored{
		raw: rawEvent{
			ID: "broken", CalendarID: "cal1",
			StartTime: at.Unix(), EndTime: at.Add(time.Hour).Unix(),
			StartTimezone: "Europe/Vienna", EndTimezone: "Europe/Vienna",
		},
		readErr: errRead,
	}
}

func overrideStored(t *testing.T, at time.Time, title string) stored {
	t.Helper()
	id := ical.Timed(at, "Europe/Vienna")
	return stored{
		raw: rawEvent{ID: "override", CalendarID: "cal1", UID: "uid-1"},
		model: ical.VEvent{
			UID:          "uid-1",
			Summary:      title,
			Start:        ical.Timed(at.Add(90*time.Minute), "Europe/Vienna"),
			End:          ical.Timed(at.Add(120*time.Minute), "Europe/Vienna"),
			RecurrenceID: &id,
		},
	}
}

// daysAtVienna is the window covering the given days of 2026, read from Vienna.
func daysAtVienna(t *testing.T, fromMonth, fromDay, toMonth, toDay int) ical.Window {
	t.Helper()
	return ical.Days(atVienna(t, fromMonth, fromDay, 0), atVienna(t, toMonth, toDay, 0))
}

// A series is stored once and happens many times, so a window has to report the
// occurrences rather than the record.
func TestExpandTurnsASeriesIntoItsOccurrences(t *testing.T) {
	rows := expand([]stored{seriesStored(t, "FREQ=WEEKLY;COUNT=4")}, daysAtVienna(t, 4, 1, 4, 30))
	if len(rows) != 4 {
		t.Fatalf("got %d rows, want one per occurrence", len(rows))
	}
	for i, r := range rows {
		if r.EventID != "master" {
			t.Errorf("row %d is addressed by %q, want the series", i, r.EventID)
		}
		if r.Occurrence == "" || r.Number != i+1 {
			t.Errorf("row %d = %+v", i, r)
		}
	}
	if rows[0].Occurrence != "2026-04-06T09:00" {
		t.Errorf("first occurrence = %q", rows[0].Occurrence)
	}
}

func TestExpandReportsOnlyTheOccurrencesInTheWindow(t *testing.T) {
	// The record itself is dated in April; asking about one week in May must answer
	// with that week's occurrence and nothing else.
	rows := expand([]stored{seriesStored(t, "FREQ=WEEKLY;COUNT=20")}, daysAtVienna(t, 5, 4, 5, 10))
	if len(rows) != 1 {
		t.Fatalf("got %d rows, want one", len(rows))
	}
	if rows[0].Occurrence != "2026-05-04T09:00" {
		t.Errorf("occurrence = %q", rows[0].Occurrence)
	}
}

// An occurrence edited on its own is stored separately. It replaces the one the
// rule would have generated, and keeps the reference it had before it was edited,
// so a reference does not change the first time somebody edits an occurrence.
func TestExpandLetsAnEditedOccurrenceReplaceTheGeneratedOne(t *testing.T) {
	at := atVienna(t, 4, 13, 9)
	rows := expand([]stored{
		seriesStored(t, "FREQ=WEEKLY;COUNT=3"),
		overrideStored(t, at, "Standup (long)"),
	}, daysAtVienna(t, 4, 1, 4, 30))

	if len(rows) != 3 {
		t.Fatalf("got %d rows, want three", len(rows))
	}
	var edited *Event
	for i := range rows {
		if rows[i].Title == "Standup (long)" {
			edited = &rows[i]
		}
	}
	if edited == nil {
		t.Fatal("the edited occurrence is missing from the window")
	}
	if edited.EventID != "master" || edited.StoredID != "override" {
		t.Errorf("the edited occurrence is addressed by %q/%q, want the series and its own record", edited.EventID, edited.StoredID)
	}
	if edited.Occurrence != "2026-04-13T09:00" {
		t.Errorf("the edited occurrence is named %q, want its original start", edited.Occurrence)
	}
	if edited.RRule == "" {
		t.Error("the edited occurrence does not report that it belongs to a series")
	}
	for _, r := range rows {
		if r.Occurrence == "2026-04-13T09:00" && r.Title == "Standup" {
			t.Error("the generated occurrence was reported alongside the edited one")
		}
	}
}

func TestExpandStillReportsAnEventItCannotRead(t *testing.T) {
	// A row you cannot read is worth seeing; it just cannot be expanded or written.
	at := atVienna(t, 4, 16, 9)
	e := unreadableStored(at)
	rows := expand([]stored{e}, daysAtVienna(t, 4, 16, 4, 16))
	if len(rows) != 1 || rows[0].EventID != "broken" || rows[0].Title != "" {
		t.Errorf("expand = %+v", rows)
	}
	// And it is placed by the times Proton keeps in the clear, so it is left out of a
	// window it does not touch like anything else.
	if rows := expand([]stored{e}, daysAtVienna(t, 4, 17, 4, 17)); len(rows) != 0 {
		t.Errorf("an unreadable event was reported outside its window: %+v", rows)
	}
}

// The endpoint is asked for more than the window holds, so a one-off has to be put
// to the window like everything else. Without that, the days reported are the
// server's idea of the range rather than the one that was asked for.
func TestExpandReportsOnlyTheOneOffEventsInTheWindow(t *testing.T) {
	holiday := allDayStored("holiday", time.Date(2026, 8, 15, 0, 0, 0, 0, time.UTC))
	if rows := expand([]stored{holiday}, daysAtVienna(t, 8, 14, 8, 14)); len(rows) != 0 {
		t.Errorf("an all-day event on the day after the last one was reported: %+v", rows)
	}
	rows := expand([]stored{holiday}, daysAtVienna(t, 8, 15, 8, 15))
	if len(rows) != 1 {
		t.Fatalf("the all-day event is missing from its own day: %+v", rows)
	}
	if !rows[0].AllDay || rows[0].End.Sub(rows[0].Start) != 24*time.Hour {
		t.Errorf("the all-day row runs %v, want a whole day: %+v", rows[0].End.Sub(rows[0].Start), rows[0])
	}
}

// An occurrence edited on its own is a record of its own, and answers the same
// question about the window as the rest.
func TestExpandReportsOnlyTheEditedOccurrencesInTheWindow(t *testing.T) {
	at := atVienna(t, 4, 13, 9)
	events := []stored{
		seriesStored(t, "FREQ=WEEKLY;COUNT=3"),
		overrideStored(t, at, "Standup (long)"),
	}
	rows := expand(events, daysAtVienna(t, 4, 20, 4, 20))
	for _, r := range rows {
		if r.Title == "Standup (long)" {
			t.Errorf("an edited occurrence outside the window was reported: %+v", r)
		}
	}
}

var errRead = &readError{}

type readError struct{}

func (*readError) Error() string { return "cannot read" }

// ── the patch ──

func TestPatchLeavesUnmentionedFieldsAlone(t *testing.T) {
	start := atVienna(t, 4, 6, 9)
	v := ical.VEvent{
		UID: "u", Summary: "Standup", Location: "Meet", Description: "notes",
		Start: ical.Timed(start, "Europe/Vienna"),
		End:   ical.Timed(start.Add(15*time.Minute), "Europe/Vienna"),
		RRule: "FREQ=WEEKLY;COUNT=4",
		ExDates: []ical.DateTime{
			ical.Timed(start.AddDate(0, 0, 7), "Europe/Vienna"),
		},
	}
	title := "Renamed"
	out := mustApply(t, EventPatch{Title: &title}, v)

	if out.Summary != "Renamed" {
		t.Errorf("title = %q", out.Summary)
	}
	if out.Location != "Meet" || out.Description != "notes" {
		t.Errorf("a rename dropped other content: %+v", out)
	}
	if out.RRule != v.RRule {
		t.Errorf("a rename dropped the recurrence: %q", out.RRule)
	}
	if len(out.ExDates) != 1 {
		t.Errorf("a rename dropped the exclusions: %+v", out.ExDates)
	}
	if !out.Start.Equal(v.Start) || out.Start.TZID != v.Start.TZID {
		t.Errorf("a rename moved the event: %+v", out.Start)
	}
}

func TestPatchKeepsTheLengthWhenOnlyTheStartMoves(t *testing.T) {
	v := timedEvent(t, 30*time.Minute)
	moved := ical.Timed(atVienna(t, 4, 6, 12), "Europe/Vienna")
	out := mustApply(t, EventPatch{Start: &moved}, v)
	if out.Duration() != 30*time.Minute {
		t.Errorf("duration = %v, want the length it had", out.Duration())
	}
	if !out.Start.Time.Equal(moved.Time) {
		t.Errorf("start = %v", out.Start.Time)
	}
}

func TestPatchTurningAnEventAllDayGivesItAWholeDay(t *testing.T) {
	v := timedEvent(t, 30*time.Minute)
	yes := true
	out := mustApply(t, EventPatch{AllDay: &yes}, v)
	if !out.Start.AllDay || !out.End.AllDay {
		t.Fatalf("out = %+v", out)
	}
	if out.Start.String() != "2026-04-06" || out.End.String() != "2026-04-07" {
		t.Errorf("an all-day event runs %s to %s", out.Start.String(), out.End.String())
	}
}

// A time of day is what an all-day event lacks, so writing one is what asks for
// it back: the day it named is replaced by the moment, and the length comes with
// the change, since a whole day is not a length a meeting can have.
func TestPatchGivingAnAllDayEventATimeOfDayMakesItATimedOne(t *testing.T) {
	v := allDayEvent(t, 4, 6, 1)
	start := ical.Timed(atVienna(t, 4, 6, 13), "Europe/Vienna")
	hour := time.Hour
	out := mustApply(t, EventPatch{Start: &start, Duration: &hour}, v)
	if out.Start.AllDay || out.End.AllDay {
		t.Fatalf("the event is still all-day: %+v", out)
	}
	if !out.Start.Time.Equal(start.Time) || out.Duration() != time.Hour {
		t.Errorf("the event runs %v for %v, want 13:00 for an hour", out.Start.Wall(), out.Duration())
	}
	if out.Start.TZID != "Europe/Vienna" {
		t.Errorf("the event is written against %q", out.Start.TZID)
	}
}

// A day names which day, not which time of day. Moving a meeting to Monday moves
// it to Monday morning, and moving a holiday to Monday keeps it a whole day.
func TestPatchMovingByADayLeavesTheKindAndTheClockAlone(t *testing.T) {
	day := ical.Day(atVienna(t, 4, 20, 0))

	timed := mustApply(t, EventPatch{Start: &day}, timedEvent(t, 30*time.Minute))
	if timed.Start.AllDay {
		t.Fatalf("a bare day made a meeting all-day: %+v", timed)
	}
	if got := timed.Start.Wall().Format("2006-01-02 15:04"); got != "2026-04-20 09:00" {
		t.Errorf("the meeting moved to %s, want its own time of day on the new day", got)
	}
	if timed.Start.TZID != "Europe/Vienna" || timed.Duration() != 30*time.Minute {
		t.Errorf("a move changed the zone or the length: %+v", timed)
	}

	whole := mustApply(t, EventPatch{Start: &day}, allDayEvent(t, 4, 6, 3))
	if !whole.Start.AllDay {
		t.Fatalf("a bare day gave a whole-day event a time of day: %+v", whole)
	}
	if whole.Start.String() != "2026-04-20" || whole.End.String() != "2026-04-23" {
		t.Errorf("the three-day event moved to %s..%s", whole.Start, whole.End)
	}
}

// The zone an event is written against follows the time that was written: a new
// time of day is read in the zone the person is working in, and a day carries no
// reading to move, so the event keeps the frame it already had.
func TestPatchAnchorsToTheZoneTheNewTimeWasWrittenIn(t *testing.T) {
	amsterdam, err := time.LoadLocation("Europe/Amsterdam")
	if err != nil {
		t.Skipf("Europe/Amsterdam is not available: %v", err)
	}
	v := timedEvent(t, 30*time.Minute)

	elsewhere := ical.Timed(time.Date(2026, 4, 20, 13, 0, 0, 0, amsterdam), "Europe/Amsterdam")
	if out := mustApply(t, EventPatch{Start: &elsewhere}, v); out.Start.TZID != "Europe/Amsterdam" {
		t.Errorf("a time written elsewhere left the event on %q", out.Start.TZID)
	}
	day := ical.Day(time.Date(2026, 4, 20, 0, 0, 0, 0, amsterdam))
	if out := mustApply(t, EventPatch{Start: &day}, v); out.Start.TZID != "Europe/Vienna" {
		t.Errorf("a day moved the event to %q, want the zone it was written against", out.Start.TZID)
	}
}

// An all-day event's stored end is the midnight after its last day, and its
// length is measured in whole days from there.
func TestPatchGivingAnAllDayEventMoreDaysEndsItAfterTheLastOne(t *testing.T) {
	threeDays := 3 * 24 * time.Hour
	out := mustApply(t, EventPatch{Duration: &threeDays}, allDayEvent(t, 4, 20, 1))
	if out.Start.String() != "2026-04-20" || out.End.String() != "2026-04-23" {
		t.Errorf("a three-day event runs %s to %s", out.Start, out.End)
	}
}

func TestPatchBreaksOnlyWhenItMovesOrRepatterns(t *testing.T) {
	title := "x"
	if (EventPatch{Title: &title}).breaks() {
		t.Error("a rename counts as a breaking change")
	}
	moved := ical.Timed(atVienna(t, 4, 6, 12), "Europe/Vienna")
	if !(EventPatch{Start: &moved}).breaks() {
		t.Error("moving the event does not count as a breaking change")
	}
	hour := time.Hour
	if !(EventPatch{Duration: &hour}).breaks() {
		t.Error("changing how long it lasts does not count as a breaking change")
	}
	rule := "FREQ=DAILY"
	if !(EventPatch{RRule: &rule}).breaks() {
		t.Error("changing the pattern does not count as a breaking change")
	}
}

// timedEvent is a meeting at 09:00 Vienna on 6 April.
func timedEvent(t *testing.T, dur time.Duration) ical.VEvent {
	t.Helper()
	start := atVienna(t, 4, 6, 9)
	return ical.VEvent{
		UID:   "u",
		Start: ical.Timed(start, "Europe/Vienna"),
		End:   ical.Timed(start.Add(dur), "Europe/Vienna"),
	}
}

// allDayEvent is a whole-day event of the given length, stored the way
// iCalendar wants it: ending the midnight after its last day.
func allDayEvent(t *testing.T, month, day, days int) ical.VEvent {
	t.Helper()
	first := ical.Day(atVienna(t, month, day, 0))
	return ical.VEvent{
		UID:   "u",
		Start: first,
		End:   ical.Day(first.Time.AddDate(0, 0, days)),
	}
}

func TestPatchRefusesContradictoryReminderFlags(t *testing.T) {
	raw := rawEvent{Notifications: []rawNotification{{Type: 1, Trigger: "-PT42M"}}}
	kept, err := EventPatch{}.reminders(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(kept) != 1 || kept[0]["Trigger"] != "-PT42M" {
		t.Errorf("an unmentioned reminder list was not preserved: %v", kept)
	}
	none := []string{}
	cleared, err := EventPatch{Reminders: &none}.reminders(raw)
	if err != nil {
		t.Fatal(err)
	}
	if cleared == nil || len(cleared) != 0 {
		t.Errorf("clearing the reminders produced %v, want an empty list", cleared)
	}
}

// The colour lives beside the cards rather than in them, so every write sends it
// again: one that did not mention it would take it away.
func TestPatchCarriesAColourForwardAndWritesTheOneItIsGiven(t *testing.T) {
	had := "#EC3E7C"
	raw := rawEvent{Color: &had}

	kept := EventPatch{}.color(raw)
	if kept == nil || *kept != had {
		t.Errorf("an unmentioned colour became %v, want the one the event had", kept)
	}

	given := "#179FD9"
	set := EventPatch{Color: &given}.color(raw)
	if set == nil || *set != given {
		t.Errorf("the colour given was written as %v, want %s", set, given)
	}

	// An event that never had one keeps having none: Proton reads the field's
	// absence as "drawn in the calendar's colour", and no empty string means that.
	none := EventPatch{}.color(rawEvent{})
	if none != nil {
		t.Errorf("an event with no colour was given %v", *none)
	}
}

// ── the chain ──

func TestSeriesFindsAnOverrideAndTheOnesFromAnInstantOn(t *testing.T) {
	second := atVienna(t, 4, 13, 9)
	third := atVienna(t, 4, 20, 9)
	chain := series{
		master: seriesStored(t, "FREQ=WEEKLY;COUNT=4"),
		overrides: []stored{
			overrideStored(t, second, "second"),
			overrideStored(t, third, "third"),
		},
	}
	chain.overrides[1].raw.ID = "override-3"

	if got := chain.overrideAt(ical.Timed(second, "Europe/Vienna")); got == nil || got.model.Summary != "second" {
		t.Errorf("overrideAt = %+v", got)
	}
	if got := chain.overrideAt(ical.Timed(atVienna(t, 4, 27, 9), "Europe/Vienna")); got != nil {
		t.Errorf("overrideAt found an override that does not exist: %+v", got)
	}
	from := chain.idsFrom(ical.Timed(third, "Europe/Vienna"))
	if len(from) != 1 || from[0] != "override-3" {
		t.Errorf("idsFrom = %v, want only the one at or after the instant", from)
	}
	if len(chain.allOverrideIDs()) != 2 {
		t.Errorf("allOverrideIDs = %v", chain.allOverrideIDs())
	}
}

// Deux agendas peuvent contenir la même invitation (même UID iCalendar).
// Leur stockage et leurs exceptions restent indépendants.
func TestSearchKeepsBothCalendars(t *testing.T) {
	a := seriesStored(t, "FREQ=WEEKLY;COUNT=2")
	b := a
	b.raw.CalendarID, b.raw.ID = "cal2", "other"
	o := overrideStored(t, a.model.Start.Time, "Edited")
	events := expand([]stored{a, b, o}, daysAtVienna(t, 4, 6, 4, 15))
	if len(events) != 4 {
		t.Fatalf("got %d rows for two separate calendars", len(events))
	}
	for _, event := range events {
		if event.Title == "Edited" && event.EventID != a.raw.ID {
			t.Error("edit attached to a different calendar")
		}
	}
}

// Ces essais chiffrent puis relisent les opérations envoyées au serveur simulé.
func TestSeriesDurationKeepsExceptions(t *testing.T) {
	d := &syncDoer{t: t}
	s, ck := meetService(t, d, &fakeMeetings{})
	v := seriesStored(t, "FREQ=WEEKLY;COUNT=6").model
	skipped := v.Start.At(atVienna(t, 4, 13, 9))
	v, _ = v.ExcludeOccurrence(skipped)
	d.stored = storedAs(t, ck, v)
	edited := overrideStored(t, atVienna(t, 4, 20, 9), "Edited")
	d.others = []rawEvent{storedAs(t, ck, edited.model)}
	d.others[0].ID = "edited"
	duration := 90 * time.Minute
	patch := EventPatch{Start: &v.Start, Duration: &duration, RRule: &v.RRule}
	if _, err := s.EventUpdate(t.Context(), "cal1", "ev1", patch); err != nil {
		t.Fatal(err)
	}
	for _, op := range d.synced {
		if op["Event"] == nil {
			t.Fatal("duration change deleted an override")
		}
	}
	after := written(t, s, ck, d.stored, d.synced[len(d.synced)-1])
	if len(after.ExDates) != 1 || !after.ExDates[0].Equal(skipped) || after.End.Time.Sub(after.Start.Time) != duration {
		t.Fatalf("lost duration or cancellation: %v, %v", after.End, after.ExDates)
	}
}

func TestSplitStartsANewCountAndKeepsCancellations(t *testing.T) {
	d := &syncDoer{t: t}
	s, ck := meetService(t, d, &fakeMeetings{})
	v := seriesStored(t, "FREQ=WEEKLY;COUNT=8").model
	early, late := v.Start.At(atVienna(t, 4, 13, 9)), v.Start.At(atVienna(t, 5, 4, 9))
	v.ExDates = []ical.DateTime{early, late}
	d.stored = storedAs(t, ck, v)
	rule := "FREQ=WEEKLY;COUNT=3"
	if _, err := s.SeriesSplit(t.Context(), "cal1", "ev1", "2026-04-27T09:00", EventPatch{RRule: &rule}); err != nil {
		t.Fatal(err)
	}
	if len(d.synced) != 2 {
		t.Fatalf("got %d changes", len(d.synced))
	}
	head, tail := written(t, s, ck, d.stored, d.synced[0]), written(t, s, ck, d.stored, d.synced[1])
	if tail.RRule != rule {
		t.Errorf("new rule %q, want %q", tail.RRule, rule)
	}
	if len(head.ExDates) != 1 || !head.ExDates[0].Equal(early) || len(tail.ExDates) != 1 || !tail.ExDates[0].Equal(late) {
		t.Errorf("cancellations split incorrectly: %v / %v", head.ExDates, tail.ExDates)
	}
}

func TestSplitKeepsARescheduledMeeting(t *testing.T) {
	d := &syncDoer{t: t}
	s, ck := meetService(t, d, &fakeMeetings{})
	v := seriesStored(t, "FREQ=WEEKLY;COUNT=8").model
	d.stored = storedAs(t, ck, v)
	edited := overrideStored(t, atVienna(t, 5, 4, 9), "Edited")
	const guest = "guest@example.org"
	edited.model.Attendees = []ical.Attendee{{Email: guest, Token: "old", Role: roleOptional}}
	s.canonical = map[string]canonicalAddr{guest: guest}
	d.others = []rawEvent{storedAs(t, ck, edited.model)}
	d.others[0].ID = "edited"
	d.others[0].AttendeesInfo.Attendees = []rawAttendee{{Token: "old", Status: 3}}
	room := "Lab"
	if _, err := s.SeriesSplit(t.Context(), "cal1", "ev1", "2026-04-27T09:00", EventPatch{Location: &room}); err != nil {
		t.Fatal(err)
	}
	if len(d.synced) != 3 {
		t.Fatalf("got %d changes", len(d.synced))
	}
	after := d.synced[2]
	if after["Event"] == nil || after["ID"] != "edited" {
		t.Fatal("future override not retained")
	}
	tail := written(t, s, ck, d.stored, d.synced[1])
	changed := written(t, s, ck, d.others[0], after)
	want := attendeeToken(tail.UID, guest)
	clear := after["Event"].(map[string]any)["Attendees"].([]map[string]any)
	if len(changed.Attendees) != 1 || changed.Attendees[0].Token != want || changed.Attendees[0].Role != roleOptional ||
		len(clear) != 1 || clear[0]["Token"] != want || clear[0]["Status"] != 3 {
		t.Error("guest token, role or attendance lost when changing series")
	}
	if changed.UID != tail.UID || changed.UID == v.UID || changed.RecurrenceID == nil ||
		!changed.RecurrenceID.Equal(*edited.model.RecurrenceID) || !changed.Start.Equal(edited.model.Start) || changed.Summary != "Edited" {
		t.Fatalf("wrong series or moved date: %s %s %s", changed.UID, changed.Start, changed.Summary)
	}
}

func TestEventWithUnreadableGuestsCanBeViewedButNotRewritten(t *testing.T) {
	d := &syncDoer{t: t}
	s, ck := meetService(t, d, &fakeMeetings{})
	v := seriesStored(t, "FREQ=WEEKLY;COUNT=3").model
	d.stored = storedAs(t, ck, v)
	d.stored.AttendeesEvents = []map[string]any{{"Type": float64(3), "Data": "broken"}}
	if got, err := s.EventGet(t.Context(), "cal1", "ev1", ""); err != nil || got.Title != v.Summary {
		t.Fatalf("partial event: %v", err)
	}
	title := "Change"
	if _, err := s.EventUpdate(t.Context(), "cal1", "ev1", EventPatch{Title: &title}); err == nil || len(d.synced) != 0 {
		t.Errorf("rewrote an incomplete event: %v", err)
	}
}

func TestDeleteStopsIfTheEventCannotBeRead(t *testing.T) {
	d := &syncDoer{t: t}
	s, _ := meetService(t, d, &fakeMeetings{})
	if err := s.EventDelete(t.Context(), "cal1", "unknown"); err == nil || len(d.synced) > 0 {
		t.Fatalf("unread event: %v, sent %d operations", err, len(d.synced))
	}
}

func TestNewOccurrenceKeepsOptionalGuests(t *testing.T) {
	s := New(&attendeeDoer{}, testKeys(nil))
	b := eventBody{model: ical.VEvent{UID: "uid", Attendees: []ical.Attendee{{Email: "guest@example.org", Role: roleOptional}}}}
	if _, err := s.attachAttendees(t.Context(), &b, nil); err != nil {
		t.Fatal(err)
	}
	if len(b.model.Attendees) != 1 || b.model.Attendees[0].Role != roleOptional {
		t.Error("optional guest became required")
	}
}

func TestPreviewNamesOnlyExceptionsThatWillBeRemoved(t *testing.T) {
	d := &syncDoer{t: t}
	s, ck := meetService(t, d, &fakeMeetings{})
	v := seriesStored(t, "FREQ=WEEKLY;COUNT=8").model
	v, _ = v.ExcludeOccurrence(v.Start.At(atVienna(t, 4, 13, 9)))
	d.stored = storedAs(t, ck, v)
	for i, day := range []int{20, 27} {
		edit := overrideStored(t, atVienna(t, 4, day, 9), "Edited")
		raw := storedAs(t, ck, edit.model)
		raw.ID = []string{"kept", "removed"}[i]
		d.others = append(d.others, raw)
	}
	scope, err := s.EventScope(t.Context(), "cal1", "ev1", "", false, 1)
	if err != nil {
		t.Fatal(err)
	}
	rule := "FREQ=WEEKLY;COUNT=3"
	p := EventPatch{RRule: &rule}
	lost, err := scope.Removed(p)
	if err != nil || len(lost) != 1 || lost[0] != "2026-04-27T09:00" || len(d.synced) != 0 {
		t.Fatalf("preview = %v, %v", lost, err)
	}
	if _, err := s.EventUpdate(t.Context(), "cal1", "ev1", p); err != nil {
		t.Fatal(err)
	}
	if len(d.synced) != 2 || d.synced[0]["ID"] != "removed" || d.synced[0]["Event"] != nil {
		t.Fatal("actions differ from preview")
	}
}

func TestUnchangedRulePreservesEvenADistantException(t *testing.T) {
	v := seriesStored(t, "FREQ=DAILY").model
	view := Reach{Base: v, dates: []ical.DateTime{v.Start.At(v.Start.Time.AddDate(50, 0, 0))}}
	dur := time.Hour
	if lost, err := view.Removed(EventPatch{Duration: &dur}); err != nil || len(lost) != 0 {
		t.Errorf("duration dropped an exception: %v, %v", lost, err)
	}
}

func TestFuturePreviewCountsTheRemainingMeetings(t *testing.T) {
	d := &syncDoer{t: t}
	s, ck := meetService(t, d, &fakeMeetings{})
	v := seriesStored(t, "FREQ=WEEKLY;COUNT=8").model
	v, _ = v.ExcludeOccurrence(v.Start.At(atVienna(t, 4, 27, 9)))
	d.stored = storedAs(t, ck, v)
	edit := overrideStored(t, atVienna(t, 4, 20, 9), "Edited")
	d.others = []rawEvent{storedAs(t, ck, edit.model)}
	d.others[0].ID = "edited"
	const at = "2026-04-20T09:00"
	scope, err := s.EventScope(t.Context(), "cal1", "ev1", at, true, 2)
	if err != nil {
		t.Fatal(err)
	}
	if scope.Total == nil || *scope.Total != 5 || len(scope.Rows) != 2 || scope.Rows[1].Number != 5 || scope.Rows[0].Title != "Edited" || !scope.Base.Start.Equal(*edit.model.RecurrenceID) {
		t.Error("future preview lost an exception, the count or the original time")
	}
	one, err := s.EventScope(t.Context(), "cal1", "ev1", at, false, 2)
	if err != nil || *one.Total != 1 || !one.Base.Start.Equal(edit.model.Start) {
		t.Errorf("single edited meeting: %v", err)
	}
	if _, err := s.EventScope(t.Context(), "cal1", "ev1", v.Start.String(), true, 2); err == nil || len(d.synced) > 0 {
		t.Fatal("preview accepted a split before the first meeting or sent an update")
	}
}

func TestSplitAtAnEditedOccurrenceKeepsTheUsualTime(t *testing.T) {
	d := &syncDoer{t: t}
	s, ck := meetService(t, d, &fakeMeetings{})
	v := seriesStored(t, "FREQ=WEEKLY;COUNT=8").model
	d.stored = storedAs(t, ck, v)
	edit := overrideStored(t, atVienna(t, 4, 20, 9), "Edited")
	d.others = []rawEvent{storedAs(t, ck, edit.model)}
	d.others[0].ID = "edited"
	room := "Lab"
	if _, err := s.SeriesSplit(t.Context(), "cal1", "ev1", "2026-04-20T09:00", EventPatch{Location: &room}); err != nil {
		t.Fatal(err)
	}
	tail := written(t, s, ck, d.stored, d.synced[1])
	one := written(t, s, ck, d.others[0], d.synced[2])
	if !tail.Start.Equal(*edit.model.RecurrenceID) || tail.Summary != v.Summary || tail.RRule != "FREQ=WEEKLY;COUNT=6" ||
		!one.Start.Equal(edit.model.Start) || one.Summary != edit.model.Summary || one.Location != room {
		t.Fatalf("scheduled %s, exception %s", tail.Start, one.Start)
	}
}

func TestMoveToDayRefusesMissingAndAmbiguousTimes(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		t.Fatal(err)
	}
	d := &syncDoer{t: t}
	s, ck := meetService(t, d, &fakeMeetings{})
	start := time.Date(2026, 1, 7, 2, 30, 0, 0, loc)
	d.stored = storedAs(t, ck, ical.VEvent{UID: "day", Start: ical.Timed(start, "Europe/Paris"), End: ical.Timed(start.Add(time.Hour), "Europe/Paris")})
	for _, day := range []string{"2026-03-29", "2026-10-25"} {
		date, err := ical.ParseTime(day, loc)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.EventUpdate(t.Context(), "cal1", "ev1", EventPatch{Start: &date}); err == nil {
			t.Errorf("02:30 accepted on %s", day)
		}
	}
	if len(d.synced) != 0 {
		t.Fatal("clock ambiguity wrote a change")
	}
}
