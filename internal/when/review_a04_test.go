package when

import (
	"strings"
	"testing"
	"time"
)

// A count that overflows time.Duration parses, and the first run and every
// next one are in the past.
//
// That was the defect before the fix; this test keeps it fixed. (Found by review.)
func TestA04ARepeatLongerThanAYearIsRefused(t *testing.T) {
	now := time.Date(2026, 12, 10, 14, 0, 0, 0, time.Local)
	for _, in := range []string{
		"every 5124095576031 hours check the build",
		"every 2562048 hours check the build",
		"every 400 days check the build",
		"60주마다 check the build",
	} {
		if at, rep, _, err := Parse(in, now); err == nil {
			t.Errorf("Parse(%q) booked %s, repeating %s; want a refusal", in, at.Format(time.RFC3339), rep.String())
		}
	}
	if _, rep, _, err := Parse("every 52 weeks check the build", now); err != nil || !rep.On() {
		t.Errorf("a repeat of 52 weeks was refused: %v", err)
	}
}

// English day words and named times are cut with no word boundary, so an
// ordinary word that starts with one is read as a time and the request
// loses its first letters.
//
// That was the defect before the fix; this test keeps it fixed. (Found by review.)
func TestA04AnEnglishTimeWordEndsAtAWordBoundary(t *testing.T) {
	now := time.Date(2026, 12, 10, 14, 0, 0, 0, time.Local)
	for _, in := range []string{
		"nightly build check",
		"an hourly check of the queue",
		"a weekly report of open issues",
		"morningstar ticker update",
	} {
		at, rep, rest, err := Parse(in, now)
		if err == nil {
			t.Errorf("Parse(%q) booked %s repeat=%v with the request %q; want a refusal or the whole request", in, at.Format("2006-01-02 15:04"), rep, rest)
		}
	}
}

// "마다" after a weekday, a part of the day or a clock is the ordinary way
// to say a repeat. It is read as a single run, and "마다" opens the prompt.
// repeat.go's own comment on markerRe names this as the bug it fixed for
// "<n>분마다".
//
// That was the defect before the fix; this test keeps it fixed. (Found by review.)
func TestA04MadaAfterADayOrClockIsRefusedOrRead(t *testing.T) {
	now := time.Date(2026, 12, 10, 14, 0, 0, 0, time.Local)
	for _, in := range []string{
		"월요일마다 회의록 정리해줘",
		"아침마다 뉴스 요약해줘",
		"9시마다 빌드 확인해줘",
		"매일 아침마다 뉴스 요약해줘",
	} {
		at, rep, rest, err := Parse(in, now)
		if err == nil && (!rep.On() || strings.HasPrefix(rest, "마다")) {
			t.Errorf("Parse(%q) booked %s, repeat=%q, request %q; want a repeat with a clean request, or a refusal", in, at.Format("2006-01-02 15:04"), rep.String(), rest)
		}
	}
}

// The day after the clock is the usual English order. The day is left in
// the prompt and the booking is for the wrong day.
//
// That was the defect before the fix; this test keeps it fixed. (Found by review.)
func TestA04ADayAfterTheClockIsRefused(t *testing.T) {
	now := time.Date(2026, 12, 10, 14, 0, 0, 0, time.Local) // a Thursday
	for _, in := range []string{
		"5pm tomorrow run the tests",
		"9am on friday review the open PRs",
	} {
		at, _, rest, err := Parse(in, now)
		if err == nil {
			t.Errorf("Parse(%q) booked %s with the request %q", in, at.Format("Mon 2006-01-02 15:04"), rest)
		}
	}
}

// A date that does not exist is moved to another day instead of refused.
//
// That was the defect before the fix; this test keeps it fixed. (Found by review.)
func TestA04AnImpossibleDateIsRefused(t *testing.T) {
	now := time.Date(2026, 12, 10, 14, 0, 0, 0, time.Local)
	at, _, _, err := Parse("2027-02-31 10:00 run the tests", now)
	if err == nil {
		t.Errorf("2027-02-31 was booked as %s; want a refusal", at.Format("2006-01-02 15:04"))
	}
}

// The readings the boundary and the refusals must leave alone.
//
// That was the defect before the fix; this test keeps it fixed. (Found by review.)
func TestA04TheOrdinaryFormsStillParse(t *testing.T) {
	now := time.Date(2026, 12, 10, 14, 0, 0, 0, time.Local) // a Thursday
	for in, want := range map[string]string{
		"tomorrow 5pm run the tests":       "2026-12-11 17:00 run the tests",
		"at 9am check the queue":           "2026-12-11 09:00 check the queue",
		"9시에 오늘 일정 정리해줘":                   "2026-12-10 21:00 오늘 일정 정리해줘",
		"매일 아침마다 뉴스 요약해줘":                  "2026-12-11 09:00 뉴스 요약해줘",
		"5pm today's notes to the channel": "2026-12-10 17:00 today's notes to the channel",
		"2027-02-28 10:00 run the tests":   "2027-02-28 10:00 run the tests",
	} {
		at, _, rest, err := Parse(in, now)
		if err != nil {
			t.Errorf("Parse(%q): %v", in, err)
			continue
		}
		if got := at.Format("2006-01-02 15:04") + " " + rest; got != want {
			t.Errorf("Parse(%q) = %q, want %q", in, got, want)
		}
	}
}
