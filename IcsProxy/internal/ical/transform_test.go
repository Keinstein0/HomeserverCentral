package ical

import (
	"bytes"
	"strings"
	"testing"
	"time"

	ics "github.com/arran4/golang-ical"
)

func mustLoadLocation(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatalf("LoadLocation(%q): %v", name, err)
	}
	return loc
}

const sampleTrelloICS = "BEGIN:VCALENDAR\r\n" +
	"VERSION:2.0\r\n" +
	"PRODID:-//Tri Tech Computers//node-icalendar//EN\r\n" +
	"X-WR-CALNAME:My Trello Board\r\n" +
	"BEGIN:VEVENT\r\n" +
	"UID:card-midday-winter@trello.com\r\n" +
	"DTSTAMP:20261230T120000Z\r\n" +
	"DTSTART:20270105T110000Z\r\n" +
	"DURATION:PT1H\r\n" +
	"SUMMARY:Homework Task [ToDo]\r\n" +
	"DESCRIPTION:Card URL: https://trello.com/c/example1\r\n" +
	"URL:https://trello.com/c/example1\r\n" +
	"END:VEVENT\r\n" +
	"BEGIN:VEVENT\r\n" +
	"UID:card-midnight-cet@trello.com\r\n" +
	"DTSTAMP:20261230T120000Z\r\n" +
	"DTSTART:20270105T233000Z\r\n" +
	"DURATION:PT1H\r\n" +
	"SUMMARY:Late Night CET Crossing [ToDo]\r\n" +
	"DESCRIPTION:Should land on Jan 6 in Europe/Zurich (UTC+1)\r\n" +
	"END:VEVENT\r\n" +
	"BEGIN:VEVENT\r\n" +
	"UID:card-midnight-cest@trello.com\r\n" +
	"DTSTAMP:20261230T120000Z\r\n" +
	"DTSTART:20270715T223000Z\r\n" +
	"DTEND:20270715T233000Z\r\n" +
	"SUMMARY:Late Night CEST Crossing [Tests]\r\n" +
	"DESCRIPTION:Should land on Jul 16 in Europe/Zurich (UTC+2)\r\n" +
	"END:VEVENT\r\n" +
	"BEGIN:VEVENT\r\n" +
	"UID:card-month-rollover@trello.com\r\n" +
	"DTSTAMP:20261230T120000Z\r\n" +
	"DTSTART:20270131T100000Z\r\n" +
	"DURATION:PT1H\r\n" +
	"SUMMARY:Month Boundary\r\n" +
	"END:VEVENT\r\n" +
	"BEGIN:VEVENT\r\n" +
	"UID:card-tzid@trello.com\r\n" +
	"DTSTAMP:20261230T120000Z\r\n" +
	"DTSTART;TZID=America/New_York:20270210T200000\r\n" +
	"DTEND;TZID=America/New_York:20270210T210000\r\n" +
	"SUMMARY:New York Evening -> Zurich Next Day\r\n" +
	"END:VEVENT\r\n" +
	"BEGIN:VEVENT\r\n" +
	"UID:card-already-allday@trello.com\r\n" +
	"DTSTAMP:20261230T120000Z\r\n" +
	"DTSTART;VALUE=DATE:20270301\r\n" +
	"SUMMARY:Already All Day\r\n" +
	"END:VEVENT\r\n" +
	"END:VCALENDAR\r\n"

func TestTransformTrello(t *testing.T) {
	zurich := mustLoadLocation(t, "Europe/Zurich")

	outBytes, count, err := TransformTrello([]byte(sampleTrelloICS), zurich)
	if err != nil {
		t.Fatalf("TransformTrello error: %v", err)
	}
	if count != 6 {
		t.Fatalf("count = %d, want 6", count)
	}

	outStr := string(outBytes)
	if !strings.Contains(outStr, "X-WR-CALNAME:Trello") {
		t.Errorf("missing X-WR-CALNAME:Trello in output:\n%s", outStr)
	}
	if strings.Contains(outStr, "DURATION:") {
		t.Errorf("DURATION property must be stripped from Trello output:\n%s", outStr)
	}

	// Round-trip parse to verify RFC 5545 validity and exact dates.
	cal, err := ics.ParseCalendar(bytes.NewReader(outBytes))
	if err != nil {
		t.Fatalf("re-parse transformed Trello calendar: %v", err)
	}

	byUID := make(map[string]*ics.VEvent, len(cal.Events()))
	for _, ev := range cal.Events() {
		byUID[ev.Id()] = ev
	}

	wantDates := map[string][2]string{
		"card-midday-winter@trello.com":  {"20270105", "20270106"},
		"card-midnight-cet@trello.com":   {"20270106", "20270107"},
		"card-midnight-cest@trello.com":  {"20270716", "20270717"},
		"card-month-rollover@trello.com": {"20270131", "20270201"},
		"card-tzid@trello.com":           {"20270211", "20270212"},
		"card-already-allday@trello.com": {"20270301", "20270302"},
	}

	for uid, want := range wantDates {
		ev, ok := byUID[uid]
		if !ok {
			t.Fatalf("missing event %q", uid)
		}
		dtStart := ev.GetProperty(ics.ComponentPropertyDtStart)
		dtEnd := ev.GetProperty(ics.ComponentPropertyDtEnd)
		if dtStart == nil || dtEnd == nil {
			t.Fatalf("event %q missing DTSTART or DTEND", uid)
		}
		if dtStart.Value != want[0] || !hasValueDate(dtStart) {
			t.Errorf("event %q DTSTART = %q (params=%v), want %q VALUE=DATE", uid, dtStart.Value, dtStart.ICalParameters, want[0])
		}
		if dtEnd.Value != want[1] || !hasValueDate(dtEnd) {
			t.Errorf("event %q DTEND = %q (params=%v), want %q VALUE=DATE", uid, dtEnd.Value, dtEnd.ICalParameters, want[1])
		}
		if ev.GetProperty(ics.ComponentPropertyDuration) != nil {
			t.Errorf("event %q still has DURATION property", uid)
		}
	}

	// Verify metadata preservation on the first card.
	first := byUID["card-midday-winter@trello.com"]
	if got := first.GetProperty(ics.ComponentPropertySummary).Value; got != "Homework Task [ToDo]" {
		t.Errorf("SUMMARY = %q", got)
	}
	if got := first.GetProperty(ics.ComponentPropertyUrl).Value; got != "https://trello.com/c/example1" {
		t.Errorf("URL = %q", got)
	}
	if got := first.GetProperty(ics.ComponentPropertyDescription).Value; !strings.Contains(got, "https://trello.com/c/example1") {
		t.Errorf("DESCRIPTION = %q", got)
	}
}

// Anonymized Schulnetz fixture mirroring real Centerboard Wochenkalender output.
const sampleSchulnetzICS = "BEGIN:VCALENDAR\r\n" +
	"VERSION:2.0\r\n" +
	"METHOD:PUBLISH\r\n" +
	"PRODID:-//Centerboard Wochenkalender//DE\r\n" +
	"X-WR-CALNAME:school\r\n" +
	"URL:https://www.schulnetz.example/cindex.php?longurl=SUPER_SECRET_TOKEN&nocache=1\r\n" +
	"BEGIN:VTIMEZONE\r\n" +
	"TZID:Europe/Zurich\r\n" +
	"BEGIN:STANDARD\r\n" +
	"TZOFFSETFROM:+0200\r\n" +
	"TZOFFSETTO:+0100\r\n" +
	"TZNAME:CET\r\n" +
	"DTSTART:19961027T030000\r\n" +
	"END:STANDARD\r\n" +
	"END:VTIMEZONE\r\n" +
	// Regular lesson today (room B415)
	"BEGIN:VEVENT\r\n" +
	"UID:20261015et42253et07:30et08:15etB415@centerboard.ch\r\n" +
	"DTSTAMP:20261015T060000Z\r\n" +
	"DTSTART;TZID=Europe/Zurich:20261015T073000\r\n" +
	"DTEND;TZID=Europe/Zurich:20261015T081500\r\n" +
	"LOCATION:B415\r\n" +
	"SUMMARY:INF_C1A\r\n" +
	"DESCRIPTION:\r\n" +
	"PRIORITY:1\r\n" +
	"CLASS:PUBLIC\r\n" +
	"END:VEVENT\r\n" +
	// Regular PE lesson today (named gym suffix "Telli")
	"BEGIN:VEVENT\r\n" +
	"UID:20261015et46434et15:30et16:15etTelli@centerboard.ch\r\n" +
	"DTSTAMP:20261015T060000Z\r\n" +
	"DTSTART;TZID=Europe/Zurich:20261015T153000\r\n" +
	"DTEND;TZID=Europe/Zurich:20261015T161500\r\n" +
	"LOCATION:Telli\r\n" +
	"SUMMARY:spm 3.1\r\n" +
	"DESCRIPTION:\r\n" +
	"PRIORITY:1\r\n" +
	"CLASS:PUBLIC\r\n" +
	"END:VEVENT\r\n" +
	// Regular lesson tomorrow (must be excluded from today's lessons)
	"BEGIN:VEVENT\r\n" +
	"UID:20261016et42241et08:20et09:05et211@centerboard.ch\r\n" +
	"DTSTAMP:20261015T060000Z\r\n" +
	"DTSTART;TZID=Europe/Zurich:20261016T082000\r\n" +
	"DTEND;TZID=Europe/Zurich:20261016T090500\r\n" +
	"LOCATION:211\r\n" +
	"SUMMARY:MAT_C1A\r\n" +
	"DESCRIPTION:\r\n" +
	"PRIORITY:1\r\n" +
	"CLASS:PUBLIC\r\n" +
	"END:VEVENT\r\n" +
	// Timed exam today (must go to events, NOT lessons)
	"BEGIN:VEVENT\r\n" +
	"UID:20261015etP_64202et11:25et12:10etPruefung@centerboard.ch\r\n" +
	"DTSTAMP:20261015T060000Z\r\n" +
	"DTSTART;TZID=Europe/Zurich:20261015T112500\r\n" +
	"DTEND;TZID=Europe/Zurich:20261015T121000\r\n" +
	"LOCATION:\r\n" +
	"SUMMARY:FRA_C1A Vocab Exam\r\n" +
	"DESCRIPTION:\r\n" +
	"PRIORITY:1\r\n" +
	"CLASS:PUBLIC\r\n" +
	"END:VEVENT\r\n" +
	// All-day exam in the future
	"BEGIN:VEVENT\r\n" +
	"UID:20261021etP_64203etetetPruefung@centerboard.ch\r\n" +
	"DTSTAMP:20261015T060000Z\r\n" +
	"DTSTART;VALUE=DATE:20261021\r\n" +
	"DURATION:P1D\r\n" +
	"LOCATION:\r\n" +
	"SUMMARY:DEU_C1A Essay\r\n" +
	"DESCRIPTION:\r\n" +
	"PRIORITY:1\r\n" +
	"CLASS:PUBLIC\r\n" +
	"END:VEVENT\r\n" +
	// Timed special school event
	"BEGIN:VEVENT\r\n" +
	"UID:20261110etT_22394et18:00:00et21:00:00etTermin@centerboard.ch\r\n" +
	"DTSTAMP:20261015T060000Z\r\n" +
	"DTSTART;TZID=Europe/Zurich:20261110T180000\r\n" +
	"DTEND;TZID=Europe/Zurich:20261110T210000\r\n" +
	"LOCATION:\r\n" +
	"SUMMARY:Project Presentations\r\n" +
	"DESCRIPTION:\r\n" +
	"PRIORITY:1\r\n" +
	"CLASS:PUBLIC\r\n" +
	"END:VEVENT\r\n" +
	// All-day special event
	"BEGIN:VEVENT\r\n" +
	"UID:20261112etT_7414etetetTermin@centerboard.ch\r\n" +
	"DTSTAMP:20261015T060000Z\r\n" +
	"DTSTART;VALUE=DATE:20261112\r\n" +
	"DURATION:P1D\r\n" +
	"LOCATION:Campus B\r\n" +
	"SUMMARY:Workshop Day\r\n" +
	"DESCRIPTION:\r\n" +
	"PRIORITY:1\r\n" +
	"CLASS:PUBLIC\r\n" +
	"END:VEVENT\r\n" +
	// Multi-day vacation (T_frn_)
	"BEGIN:VEVENT\r\n" +
	"UID:20261221etT_frn_48etetetTermin@centerboard.ch\r\n" +
	"DTSTAMP:20261015T060000Z\r\n" +
	"DTSTART;VALUE=DATE:20261221\r\n" +
	"DURATION:P12D\r\n" +
	"LOCATION:\r\n" +
	"SUMMARY:Winter Vacation\r\n" +
	"DESCRIPTION:\r\n" +
	"PRIORITY:1\r\n" +
	"CLASS:PUBLIC\r\n" +
	"END:VEVENT\r\n" +
	"END:VCALENDAR\r\n"

func TestClassifySchulnetzEvent(t *testing.T) {
	cal, err := ics.ParseCalendar(strings.NewReader(sampleSchulnetzICS))
	if err != nil {
		t.Fatalf("parse fixture: %v", err)
	}

	want := map[string]EventKind{
		"20261015et42253et07:30et08:15etB415@centerboard.ch":           KindLesson,
		"20261015et46434et15:30et16:15etTelli@centerboard.ch":          KindLesson,
		"20261016et42241et08:20et09:05et211@centerboard.ch":            KindLesson,
		"20261015etP_64202et11:25et12:10etPruefung@centerboard.ch":     KindEvent,
		"20261021etP_64203etetetPruefung@centerboard.ch":               KindEvent,
		"20261110etT_22394et18:00:00et21:00:00etTermin@centerboard.ch": KindEvent,
		"20261112etT_7414etetetTermin@centerboard.ch":                  KindEvent,
		"20261221etT_frn_48etetetTermin@centerboard.ch":                KindEvent,
	}

	for _, ev := range cal.Events() {
		expected, ok := want[ev.Id()]
		if !ok {
			t.Fatalf("unexpected fixture UID %q", ev.Id())
		}
		if got := ClassifySchulnetzEvent(ev); got != expected {
			t.Errorf("ClassifySchulnetzEvent(%q) = %v, want %v", ev.Id(), got, expected)
		}
	}

	// Defensive fallback for unknown UID formats.
	unknownAllDay := ics.NewEvent("custom-holiday-1@example.com")
	unknownAllDay.SetAllDayStartAt(time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC))
	if got := ClassifySchulnetzEvent(unknownAllDay); got != KindEvent {
		t.Errorf("unknown all-day fallback = %v, want KindEvent", got)
	}

	unknownTimed := ics.NewEvent("custom-lesson-1@example.com")
	unknownTimed.SetStartAt(time.Date(2026, 10, 15, 8, 0, 0, 0, time.UTC))
	if got := ClassifySchulnetzEvent(unknownTimed); got != KindLesson {
		t.Errorf("unknown timed fallback = %v, want KindLesson", got)
	}
}

func TestFilterSchulnetzLessonsToday(t *testing.T) {
	zurich := mustLoadLocation(t, "Europe/Zurich")
	// 2026-10-15 10:00 CEST in Europe/Zurich
	now := time.Date(2026, 10, 15, 8, 0, 0, 0, time.UTC)

	outBytes, count, err := FilterSchulnetzLessonsToday([]byte(sampleSchulnetzICS), zurich, now)
	if err != nil {
		t.Fatalf("FilterSchulnetzLessonsToday error: %v", err)
	}
	if count != 2 {
		t.Fatalf("count = %d, want 2", count)
	}

	outStr := string(outBytes)
	if !strings.Contains(outStr, "X-WR-CALNAME:Schulnetz (Today)") {
		t.Errorf("missing X-WR-CALNAME:Schulnetz (Today)")
	}
	if strings.Contains(outStr, "SUPER_SECRET_TOKEN") {
		t.Errorf("upstream secret URL leaked into output")
	}
	if !strings.Contains(outStr, "BEGIN:VTIMEZONE") {
		t.Errorf("expected VTIMEZONE to be preserved")
	}

	cal, err := ics.ParseCalendar(bytes.NewReader(outBytes))
	if err != nil {
		t.Fatalf("re-parse lessons calendar: %v", err)
	}
	if len(cal.Events()) != 2 {
		t.Fatalf("parsed events = %d, want 2", len(cal.Events()))
	}

	uids := map[string]bool{}
	for _, ev := range cal.Events() {
		uids[ev.Id()] = true
	}
	if !uids["20261015et42253et07:30et08:15etB415@centerboard.ch"] ||
		!uids["20261015et46434et15:30et16:15etTelli@centerboard.ch"] {
		t.Errorf("unexpected lesson UIDs: %v", uids)
	}

	// On a day with no lessons -> valid empty calendar (0 events).
	noLessonDay := time.Date(2026, 10, 18, 12, 0, 0, 0, zurich)
	emptyBytes, emptyCount, err := FilterSchulnetzLessonsToday([]byte(sampleSchulnetzICS), zurich, noLessonDay)
	if err != nil {
		t.Fatalf("empty day error: %v", err)
	}
	if emptyCount != 0 {
		t.Fatalf("empty day count = %d, want 0", emptyCount)
	}
	if !strings.Contains(string(emptyBytes), "BEGIN:VCALENDAR") {
		t.Errorf("expected valid VCALENDAR wrapper on empty day")
	}
}

func TestFilterSchulnetzEvents(t *testing.T) {
	zurich := mustLoadLocation(t, "Europe/Zurich")

	outBytes, count, err := FilterSchulnetzEvents([]byte(sampleSchulnetzICS), zurich)
	if err != nil {
		t.Fatalf("FilterSchulnetzEvents error: %v", err)
	}
	if count != 5 {
		t.Fatalf("count = %d, want 5 (2 exams + 2 events + 1 vacation)", count)
	}

	outStr := string(outBytes)
	if !strings.Contains(outStr, "X-WR-CALNAME:Schulnetz (Events)") {
		t.Errorf("missing X-WR-CALNAME:Schulnetz (Events)")
	}
	if strings.Contains(outStr, "SUPER_SECRET_TOKEN") {
		t.Errorf("upstream secret URL leaked into output")
	}
	if !strings.Contains(outStr, "DURATION:P12D") {
		t.Errorf("expected vacation DURATION:P12D to be preserved")
	}

	cal, err := ics.ParseCalendar(bytes.NewReader(outBytes))
	if err != nil {
		t.Fatalf("re-parse events calendar: %v", err)
	}
	if len(cal.Events()) != 5 {
		t.Fatalf("parsed events = %d, want 5", len(cal.Events()))
	}
	for _, ev := range cal.Events() {
		if ClassifySchulnetzEvent(ev) != KindEvent {
			t.Errorf("non-event slipped into events feed: %q", ev.Id())
		}
	}
}
