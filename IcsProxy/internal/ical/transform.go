package ical

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	ics "github.com/arran4/golang-ical"
)

const (
	ProdID                  = "-//HomeserverCentral//IcsProxy//EN"
	CalNameTrello           = "Trello"
	CalNameSchulnetzLessons = "Schulnetz (Today)"
	CalNameSchulnetzEvents  = "Schulnetz (Events)"
)

// EventKind distinguishes regular Schulnetz timetable lessons from exams,
// vacations, holidays, and special school events.
type EventKind int

const (
	KindLesson EventKind = iota
	KindEvent
)

// centerboardUIDRe matches Schulnetz (Centerboard Wochenkalender) UIDs:
//
//	<YYYYMMDD>et<ID>et<START>et<END>et<SUFFIX>
//
// Examples:
//   - Regular lesson: 20260703et42253et07:30et08:15etB415@centerboard.ch
//   - Exam (timed):   20260910etP_64202et11:25et12:10etPruefung@centerboard.ch
//   - Exam (all-day): 20261021etP_64203etetetPruefung@centerboard.ch
//   - Event:          20260915etT_20873et14:00:00et22:00:00etTermin@centerboard.ch
//   - Vacation:       20260706etT_frn_45etetetTermin@centerboard.ch
var centerboardUIDRe = regexp.MustCompile(
	`^(\d{8})et(T_frn_\d+|T_\d+|P_\d+|\d+)et(\d{2}:\d{2}(?::\d{2})?)?et(\d{2}:\d{2}(?::\d{2})?)?et(.*)$`,
)

// TransformTrello parses a Trello .ics feed and converts every VEVENT into a
// single-day all-day event (VALUE=DATE) anchored to the event's local date in loc.
// Any upstream DURATION property is stripped so the resulting VEVENT conforms to
// RFC 5545 section 3.6.1 (which forbids both DTEND and DURATION).
func TransformTrello(raw []byte, loc *time.Location) ([]byte, int, error) {
	if loc == nil {
		loc = time.UTC
	}

	in, err := ics.ParseCalendar(bytes.NewReader(raw))
	if err != nil {
		return nil, 0, fmt.Errorf("parse trello calendar: %w", err)
	}

	out := newOutputCalendar(CalNameTrello, loc)
	count := 0

	for _, ev := range in.Events() {
		start, _, err := parseDTStartLocal(ev, loc)
		if err != nil {
			continue
		}

		localDate := time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, loc)
		nextDate := localDate.AddDate(0, 0, 1)

		cloned := cloneEventWithoutTiming(ev)
		cloned.SetAllDayStartAt(localDate)
		cloned.SetAllDayEndAt(nextDate)

		out.AddVEvent(cloned)
		count++
	}

	return []byte(out.Serialize()), count, nil
}

// FilterSchulnetzLessonsToday parses a Schulnetz .ics feed and returns only
// regular timetable lessons occurring on the calendar date of now in loc.
func FilterSchulnetzLessonsToday(raw []byte, loc *time.Location, now time.Time) ([]byte, int, error) {
	if loc == nil {
		loc = time.UTC
	}

	in, err := ics.ParseCalendar(bytes.NewReader(raw))
	if err != nil {
		return nil, 0, fmt.Errorf("parse schulnetz calendar: %w", err)
	}

	out := newOutputCalendar(CalNameSchulnetzLessons, loc)
	copyTimezones(in, out)

	todayY, todayM, todayD := now.In(loc).Date()
	count := 0

	for _, ev := range in.Events() {
		if ClassifySchulnetzEvent(ev) != KindLesson {
			continue
		}
		start, _, err := parseDTStartLocal(ev, loc)
		if err != nil {
			continue
		}
		y, m, d := start.Date()
		if y != todayY || m != todayM || d != todayD {
			continue
		}

		out.AddVEvent(ev)
		count++
	}

	return []byte(out.Serialize()), count, nil
}

// FilterSchulnetzEvents parses a Schulnetz .ics feed and returns all non-lesson
// events (exams, school events, vacations, holidays) across the full timeline.
func FilterSchulnetzEvents(raw []byte, loc *time.Location) ([]byte, int, error) {
	if loc == nil {
		loc = time.UTC
	}

	in, err := ics.ParseCalendar(bytes.NewReader(raw))
	if err != nil {
		return nil, 0, fmt.Errorf("parse schulnetz calendar: %w", err)
	}

	out := newOutputCalendar(CalNameSchulnetzEvents, loc)
	copyTimezones(in, out)

	count := 0
	for _, ev := range in.Events() {
		if ClassifySchulnetzEvent(ev) != KindEvent {
			continue
		}
		out.AddVEvent(ev)
		count++
	}

	return []byte(out.Serialize()), count, nil
}

// ClassifySchulnetzEvent determines whether a Schulnetz VEVENT is a regular
// timetable lesson or a non-lesson event (exam, special event, vacation).
func ClassifySchulnetzEvent(ev *ics.VEvent) EventKind {
	if ev == nil {
		return KindEvent
	}

	uid := strings.TrimSpace(ev.Id())
	localUID := uid
	if at := strings.IndexByte(localUID, '@'); at >= 0 {
		localUID = localUID[:at]
	}

	if matches := centerboardUIDRe.FindStringSubmatch(localUID); matches != nil {
		id := matches[2]
		suffix := strings.ToLower(strings.TrimSpace(matches[5]))

		if strings.HasPrefix(id, "P_") || strings.HasPrefix(id, "T_") {
			return KindEvent
		}
		if suffix == "pruefung" || suffix == "termin" {
			return KindEvent
		}
		if isAllDigits(id) && !isAllDayEvent(ev) {
			return KindLesson
		}
		return KindEvent
	}

	// Defensive fallback for any non-Centerboard UID format:
	// keep all-day entries in the events feed so exams/holidays are never dropped.
	if isAllDayEvent(ev) {
		return KindEvent
	}
	return KindLesson
}

func newOutputCalendar(calName string, loc *time.Location) *ics.Calendar {
	cal := ics.NewCalendar()
	cal.SetProductId(ProdID)
	cal.SetVersion("2.0")
	cal.SetCalscale("GREGORIAN")
	cal.SetMethod(ics.MethodPublish)
	cal.SetName(calName)
	cal.SetXWRCalName(calName)
	cal.SetXWRTimezone(loc.String())
	return cal
}

func copyTimezones(in, out *ics.Calendar) {
	for _, tz := range in.Timezones() {
		out.AddVTimezone(tz)
	}
}

func cloneEventWithoutTiming(ev *ics.VEvent) *ics.VEvent {
	cloned := &ics.VEvent{
		ComponentBase: ics.ComponentBase{
			Properties: make([]ics.IANAProperty, 0, len(ev.Properties)+2),
			Components: append([]ics.Component(nil), ev.Components...),
		},
	}

	for _, prop := range ev.Properties {
		token := strings.ToUpper(prop.IANAToken)
		if token == string(ics.ComponentPropertyDtStart) ||
			token == string(ics.ComponentPropertyDtEnd) ||
			token == string(ics.ComponentPropertyDuration) {
			continue
		}
		copiedParams := make(map[string][]string, len(prop.ICalParameters))
		for k, vals := range prop.ICalParameters {
			copiedParams[k] = append([]string(nil), vals...)
		}
		cloned.Properties = append(cloned.Properties, ics.IANAProperty{
			BaseProperty: ics.BaseProperty{
				IANAToken:      prop.IANAToken,
				ICalParameters: copiedParams,
				Value:          prop.Value,
			},
		})
	}

	return cloned
}

func parseDTStartLocal(ev *ics.VEvent, loc *time.Location) (time.Time, bool, error) {
	prop := ev.GetProperty(ics.ComponentPropertyDtStart)
	if prop == nil {
		return time.Time{}, false, errors.New("missing DTSTART")
	}

	val := strings.TrimSpace(prop.Value)
	if val == "" {
		return time.Time{}, false, errors.New("empty DTSTART")
	}

	if hasValueDate(prop) || (len(val) == 8 && isAllDigits(val)) {
		t, err := time.ParseInLocation("20060102", val, loc)
		if err != nil {
			return time.Time{}, false, fmt.Errorf("parse all-day DTSTART %q: %w", val, err)
		}
		return t, true, nil
	}

	if strings.HasSuffix(val, "Z") {
		t, err := time.Parse("20060102T150405Z", val)
		if err != nil {
			return time.Time{}, false, fmt.Errorf("parse UTC DTSTART %q: %w", val, err)
		}
		return t.In(loc), false, nil
	}

	parseLoc := loc
	if tzids := prop.ICalParameters["TZID"]; len(tzids) > 0 && tzids[0] != "" {
		if loaded, err := time.LoadLocation(tzids[0]); err == nil {
			parseLoc = loaded
		}
	}

	t, err := time.ParseInLocation("20060102T150405", val, parseLoc)
	if err != nil {
		return time.Time{}, false, fmt.Errorf("parse local DTSTART %q: %w", val, err)
	}
	return t.In(loc), false, nil
}

func isAllDayEvent(ev *ics.VEvent) bool {
	prop := ev.GetProperty(ics.ComponentPropertyDtStart)
	if prop == nil {
		return false
	}
	val := strings.TrimSpace(prop.Value)
	return hasValueDate(prop) || (len(val) == 8 && isAllDigits(val))
}

func hasValueDate(prop *ics.IANAProperty) bool {
	for _, v := range prop.ICalParameters["VALUE"] {
		if strings.EqualFold(v, "DATE") {
			return true
		}
	}
	return false
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
