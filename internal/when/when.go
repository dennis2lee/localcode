// Package when turns the front of a sentence into a time.
//
// "/schedule 30분 뒤 run the tests" has to split into a moment and a
// request, and the split is the whole difficulty: the text is one string
// and only the person typing knows where the time ends.
//
// This is deliberately not the model's job. A local model asked for a
// timestamp gets the year wrong occasionally, and a scheduled task is
// exactly the place where an occasional wrong answer is invisible until
// the day it matters. Parsing here is a small amount of code that is
// testable, says no clearly, and is the same on every machine and every
// model. The caller echoes what was parsed back, so a wrong reading is
// caught before the work is booked rather than after it fails to happen.
package when

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Parse reads a leading time expression and returns the moment it names
// and the rest of the text.
//
// now is passed in rather than read, so a test can ask what "tomorrow
// morning" means without waiting for tomorrow.
//
// Two rules decide the awkward cases, and both are the reading a person
// means:
//
//   - A clock time that has already gone today is tomorrow. Typing "3시에"
//     at four in the afternoon means the next three o'clock; booking a
//     moment in the past would be a request nothing can honour.
//   - A bare time with no request after it is not a schedule. There is
//     nothing to run, and reporting that is better than booking silence.
func Parse(text string, now time.Time) (at time.Time, rep Repeat, rest string, err error) {
	s := strings.TrimSpace(text)
	if s == "" {
		return time.Time{}, Repeat{}, "", fmt.Errorf("say when, and what to do: %s", Examples)
	}
	if word, ok := leadingWord(s, vagueWords); ok {
		// "나중에", "later", "soon". A scheduler cannot pick a moment on
		// somebody's behalf, and picking one anyway is worse than saying
		// so: the work would happen at a time nobody chose.
		return time.Time{}, Repeat{}, "", fmt.Errorf("%q is not a time. Say when: %s", word, Examples)
	}
	// The repeat comes off the front first, and what is left is the first
	// occurrence read by the ordinary rules: "매일 9시 run the tests" is
	// the daily rule plus "9시 run the tests".
	rep, s, err = TakeRepeat(s)
	if err != nil {
		return time.Time{}, Repeat{}, "", err
	}
	if rep.On() && startsWithRequest(s, now) {
		// A repeat with no time of day in it: "1시간마다 check the build",
		// "매일 report". One step from now, for every unit alike — that is
		// a reading rather than a guess, and the confirmation echoes the
		// first run back before anything is booked. Picking nine in the
		// morning for "매일" would be the guess.
		return now.Add(rep.step(now).Sub(now)).Truncate(time.Second), rep, s, requireRequest(s)
	}

	for _, try := range []func(string, time.Time) (time.Time, string, bool){
		parseAbsolute,
		parseRelative,
		parseWordNumber,
		parseWeekday,
		parseDayAndClock,
	} {
		if at, rest, ok := try(s, now); ok {
			// The particle the time was written with belongs to the time,
			// not to the request. Without this, "내일 아침에 테스트
			// 돌려줘" booked the right moment and handed the model
			// "에 테스트 돌려줘" — a success that produced a broken
			// prompt, which is worse than a refusal because nothing looks
			// wrong until the answer arrives.
			rest = strings.TrimSpace(stripParticle(rest))
			// "마다" after a day or a time of day ("월요일마다",
			// "아침마다", "9시마다") was left at the head of the prompt,
			// and the booking ran once. After a repeat already said
			// ("매일 아침마다") it adds nothing; without one it is a
			// repeat this parser does not read. (Found by review.)
			if after, ok := strings.CutPrefix(rest, "마다"); ok {
				if !rep.On() {
					return time.Time{}, Repeat{}, "", fmt.Errorf("%q after a day or a time is not read as a repeat. Put the repeat first: %q, %q or %q", "마다", "매주 월요일 9시 ...", "매일 아침 ...", "매일 9시 ...")
				}
				rest = strings.TrimSpace(stripParticle(after))
			}
			// The English order with the day after the clock ("5pm
			// tomorrow"): the clock was read for today and "tomorrow" went
			// to the model as the first word of the request. (Found by
			// review.)
			if word, ok := dayAfterClock(rest); ok {
				return time.Time{}, Repeat{}, "", fmt.Errorf("%q comes after the time, which is not read. Put the day first, e.g. %q", word, "tomorrow 5pm run the tests")
			}
			if rest == "" {
				return time.Time{}, Repeat{}, "", fmt.Errorf("that says when but not what to do. Add the request after the time, e.g. %q", "30분 뒤 run the tests")
			}
			if !at.After(now) {
				// Only reachable for an absolute date in the past, since
				// the clock forms roll forward on their own.
				return time.Time{}, Repeat{}, "", fmt.Errorf("%s is in the past", at.Format("2006-01-02 15:04"))
			}
			return at, rep, rest, nil
		}
	}
	return time.Time{}, Repeat{}, "", fmt.Errorf("could not read a time from %q. %s", firstWords(s, 4), Examples)
}

// startsWithRequest reports whether what follows a repeat rule is the
// request rather than a time — "1시간마다 check" against "매일 9시 check".
// Asked by trying the time parsers and seeing whether any of them bite.
func startsWithRequest(s string, now time.Time) bool {
	for _, try := range []func(string, time.Time) (time.Time, string, bool){
		parseAbsolute, parseRelative, parseWordNumber, parseWeekday, parseDayAndClock,
	} {
		if _, _, ok := try(s, now); ok {
			return false
		}
	}
	return true
}

// requireRequest is the "you said when but not what" check, for the path
// that never reaches the loop.
func requireRequest(rest string) error {
	if strings.TrimSpace(rest) == "" {
		return fmt.Errorf("that says when but not what to do. Add the request after the time, e.g. %q", "1시간마다 check the build")
	}
	return nil
}

// Examples is the one line shown whenever a time could not be read. It is
// the whole of the documentation most people will ever look at, so it
// carries both languages and all three shapes: relative, clock, and date.
const Examples = `Try "30분 뒤", "in 2 hours", "오후 3시", "at 3pm", "내일 아침", "tomorrow 9am", or "2026-09-01 14:30".`

func firstWords(s string, n int) string {
	f := strings.Fields(s)
	if len(f) > n {
		f = f[:n]
	}
	return strings.Join(f, " ")
}

// ---- absolute ----

var absoluteRe = regexp.MustCompile(`^(\d{4})-(\d{2})-(\d{2})(?:[ T](\d{1,2}):(\d{2}))?\b`)

// parseAbsolute reads "2026-09-01" or "2026-09-01 14:30". A date with no
// clock means nine in the morning rather than midnight: a date typed
// without a time means "that day", and the start of a working day is a
// better guess at what somebody meant by it than the first second of it.
func parseAbsolute(s string, now time.Time) (time.Time, string, bool) {
	m := absoluteRe.FindStringSubmatch(s)
	if m == nil {
		return time.Time{}, "", false
	}
	year, _ := strconv.Atoi(m[1])
	month, _ := strconv.Atoi(m[2])
	day, _ := strconv.Atoi(m[3])
	hour, minute := 9, 0
	if m[4] != "" {
		hour, _ = strconv.Atoi(m[4])
		minute, _ = strconv.Atoi(m[5])
	}
	if month < 1 || month > 12 || day < 1 || day > 31 || hour > 23 || minute > 59 {
		return time.Time{}, "", false
	}
	at := time.Date(year, time.Month(month), day, hour, minute, 0, 0, now.Location())
	// A date that does not exist, such as February 31: time.Date moves it
	// into the next month, and that day was booked. (Found by review.)
	if at.Day() != day || int(at.Month()) != month {
		return time.Time{}, "", false
	}
	return at, s[len(m[0]):], true
}

// ---- relative ----

// Longest unit first, and a real separator at the end rather than \b:
// RE2's \b is ASCII-only, so there is no word boundary after "분" or
// "시간" and the pattern simply never matched the Korean forms it was
// written for. The clock parser then caught "2시간 뒤" as two o'clock.
var relativeRe = regexp.MustCompile(`^(?i)(?:in|after)?\s*(\d+)\s*(초|분|시간|일|seconds|second|secs|sec|minutes|minute|mins|min|hours|hour|hrs|hr|days|day|s|m|h|d)\s*(?:뒤|후|later|from now)?\s*(?:에다가|에다|에|쯤|경|께)?(?:\s+|$)`)

// parseRelative reads "30분 뒤", "in 2 hours", "2h", "3일 후".
//
// The trailing "뒤"/"후"/"later" is optional because "in 2 hours" does not
// have one and "2시간" on its own is unambiguous, and the leading "in" is
// optional for the same reason from the other side.
func parseRelative(s string, now time.Time) (time.Time, string, bool) {
	m := relativeRe.FindStringSubmatch(s)
	if m == nil {
		return time.Time{}, "", false
	}
	n, err := strconv.Atoi(m[1])
	if err != nil || n <= 0 {
		return time.Time{}, "", false
	}
	var d time.Duration
	switch strings.ToLower(m[2]) {
	case "초", "s", "sec", "secs", "second", "seconds":
		d = time.Duration(n) * time.Second
	case "분", "m", "min", "mins", "minute", "minutes":
		d = time.Duration(n) * time.Minute
	case "시간", "h", "hr", "hrs", "hour", "hours":
		d = time.Duration(n) * time.Hour
	case "일", "d", "day", "days":
		d = time.Duration(n) * 24 * time.Hour
	default:
		return time.Time{}, "", false
	}
	return now.Add(d).Truncate(time.Second), s[len(m[0]):], true
}

// wordNumbers are the counts people write out instead of typing a digit.
// A short list on purpose: "a few hours" and "a while" are not on it,
// because they are vague and the vague answer is to ask.
var wordNumbers = []struct {
	phrase string
	d      time.Duration
}{
	{"half an hour", 30 * time.Minute},
	{"half a day", 12 * time.Hour},
	{"an hour", time.Hour},
	{"a couple of hours", 2 * time.Hour},
	{"a couple hours", 2 * time.Hour},
	{"a day", 24 * time.Hour},
	{"a week", 7 * 24 * time.Hour},
	{"반나절", 12 * time.Hour},
	{"한시간", time.Hour},
	{"한 시간", time.Hour},
	{"하루", 24 * time.Hour},
	{"이틀", 48 * time.Hour},
	{"일주일", 7 * 24 * time.Hour},
}

// parseWordNumber reads "in half an hour", "한 시간 뒤".
func parseWordNumber(s string, now time.Time) (time.Time, string, bool) {
	rest := s
	for _, lead := range []string{"in", "after"} {
		if cut, ok := cutPrefixFold(rest, lead); ok {
			rest = cut
			break
		}
	}
	for _, w := range wordNumbers {
		cut, ok := cutPrefixFold(rest, w.phrase)
		if !ok {
			continue
		}
		// The trailing marker, when there is one: "한 시간 뒤에".
		for _, tail := range []string{"뒤", "후", "later", "from now"} {
			if c2, ok := cutPrefixFold(cut, tail); ok {
				cut = c2
				break
			}
		}
		return now.Add(w.d).Truncate(time.Second), cut, true
	}
	return time.Time{}, "", false
}

// ---- a day, and a clock on it ----

// dayWords move the date. Anything else leaves it today, and the clock
// decides whether "today" turns out to mean tomorrow.
var dayWords = []struct {
	word string
	days int
}{
	{"내일모레", 2}, {"모레", 2}, {"day after tomorrow", 2},
	{"내일", 1}, {"tomorrow", 1}, {"tmr", 1},
	{"오늘", 0}, {"today", 0},
}

// namedTimes are the parts of a day people name instead of a number. The
// hours are the ordinary reading of each word, and they exist because
// "내일 아침" is a far more common way to say nine in the morning than
// "내일 오전 9시" is.
var namedTimes = []struct {
	word string
	hour int
}{
	{"아침", 9}, {"morning", 9},
	{"점심", 12}, {"정오", 12}, {"noon", 12}, {"lunchtime", 12}, {"lunch", 12},
	{"오후", 15}, {"afternoon", 15},
	{"저녁", 18}, {"evening", 18},
	{"밤", 21}, {"tonight", 21}, {"night", 21},
	{"새벽", 5}, {"dawn", 5},
}

// koreanClockRe reads a clock time without consuming any trailing particle.
// Particles belong to stripParticle, which inspects the whole inventory
// longest-first ("에다가" before "에") and checks boundaryAfter: a clock
// regex that ate an optional "에" here left compound particles stranded as
// dangling fragments ("3시에다가 확인" became "다가 확인") and mangled any
// request opening with the same syllable ("3시 에러 로그" lost its "에").
var (
	koreanClockRe  = regexp.MustCompile(`^\s*(오전|오후)?\s*(\d{1,2})\s*시\s*(?:(\d{1,2})\s*분)?`)
	westernClockRe = regexp.MustCompile(`^(?i)\s*(?:at\s+)?(\d{1,2})(?::(\d{2}))?\s*(am|pm)?\b`)
)

// parseDayAndClock reads an optional day word, then an optional named
// time or clock: "내일 아침", "tomorrow 9am", "오후 3시 30분", "at 15:00",
// "tonight".
//
// Written as one function because the two halves are not independent —
// "내일" alone is a day with no time, "9am" alone is a time with no day,
// and each fills in what the other left out.
func parseDayAndClock(s string, now time.Time) (time.Time, string, bool) {
	rest := s
	days, sawDay := 0, false
	for _, d := range dayWords {
		if cut, ok := cutPrefixFold(rest, d.word); ok {
			days, sawDay, rest = d.days, true, cut
			break
		}
	}

	// The clock first, because it carries its own 오전/오후 and a named
	// part of the day would otherwise swallow the half of "오후 3시" that
	// says three: the named list matched "오후", and "3시 deploy" became
	// the request.
	if at, cut, matched, ok := parseKoreanClock(rest, now, days, sawDay, -1); matched {
		return at, cut, ok
	}

	// "at noon", "at 저녁" — the preposition belongs to the time and was
	// keeping the named forms from ever being reached.
	if cut, ok := cutPrefixFold(rest, "at"); ok {
		rest = cut
	}

	// A named part of the day: "아침", "evening", "저녁 7시". The hour it
	// names is used on its own, and as the am/pm sense of a bare clock
	// after it, which is how the pair is actually said.
	for _, n := range namedTimes {
		cut, ok := cutPrefixFold(rest, n.word)
		if !ok {
			continue
		}
		if at, c2, matched, valid := parseKoreanClock(cut, now, days, sawDay, n.hour); matched {
			return at, c2, valid
		}
		if at, c2, matched, valid := parseWesternClock(cut, now, days, sawDay, n.hour); matched {
			return at, c2, valid
		}
		return rollForward(now, days, n.hour, 0, sawDay), cut, true
	}

	if at, cut, matched, ok := parseWesternClock(rest, now, days, sawDay, -1); matched {
		return at, cut, ok
	}

	// A day word with no time at all: "내일 run the tests" means nine in
	// the morning, the same reading a bare date gets.
	if sawDay {
		return rollForward(now, days, 9, 0, true), rest, true
	}
	return time.Time{}, "", false
}

// weekdays, in both languages. The Korean forms come first and are
// matched whole; the English ones are full names only, because "sun" and
// "mon" are ordinary words and a scheduler that reads "sun" out of
// "sunset the feature flag" is worse than one that asks.
var weekdays = []struct {
	word string
	day  time.Weekday
}{
	{"일요일", time.Sunday}, {"월요일", time.Monday}, {"화요일", time.Tuesday},
	{"수요일", time.Wednesday}, {"목요일", time.Thursday}, {"금요일", time.Friday},
	{"토요일", time.Saturday},
	{"sunday", time.Sunday}, {"monday", time.Monday}, {"tuesday", time.Tuesday},
	{"wednesday", time.Wednesday}, {"thursday", time.Thursday}, {"friday", time.Friday},
	{"saturday", time.Saturday},
}

// nextWeekWords push the answer a further seven days out: "다음주
// 월요일" is not this coming Monday when today is Sunday.
var nextWeekWords = []string{"다음주", "담주", "next week", "next"}

// parseWeekday reads "금요일 저녁에 배포", "next monday review this".
//
// The next occurrence, strictly in the future: "금요일" said on a Friday
// means the Friday after this one, because a day that is already most of
// the way through is not what somebody means by naming it. "다음주" adds
// a week to whatever that came to.
func parseWeekday(s string, now time.Time) (time.Time, string, bool) {
	rest := s
	extraWeek := false
	for _, w := range nextWeekWords {
		if cut, ok := cutPrefixFold(rest, w); ok {
			extraWeek, rest = true, cut
			break
		}
	}
	for _, d := range weekdays {
		cut, ok := cutPrefixFold(rest, d.word)
		if !ok {
			continue
		}
		days := int(d.day-now.Weekday()+7) % 7
		if days == 0 {
			days = 7 // naming today's weekday means the next one
		}
		if extraWeek {
			days += 7
		}
		// The clock on that day, if one follows: "금요일 저녁", "next
		// monday at 3pm". Otherwise nine in the morning, the same
		// reading a bare date gets.
		if at, c2, ok := clockOnDay(cut, now, days); ok {
			return at, c2, true
		}
		return rollForward(now, days, 9, 0, true), cut, true
	}
	// "next" with no weekday after it is not a time. "next week" alone is
	// a range, not a moment, and picking one out of it would be choosing
	// on somebody's behalf.
	return time.Time{}, "", false
}

// clockOnDay reads an optional named part of the day and an optional
// clock, pinned to a date that has already been decided.
func clockOnDay(rest string, now time.Time, days int) (time.Time, string, bool) {
	rest = strings.TrimSpace(stripParticle(rest))
	if at, cut, matched, ok := parseKoreanClock(rest, now, days, true, -1); matched {
		return at, cut, ok
	}
	for _, n := range namedTimes {
		cut, ok := cutPrefixFold(rest, n.word)
		if !ok {
			continue
		}
		if at, c2, matched, valid := parseKoreanClock(cut, now, days, true, n.hour); matched {
			return at, c2, valid
		}
		if at, c2, matched, valid := parseWesternClock(cut, now, days, true, n.hour); matched {
			return at, c2, valid
		}
		return rollForward(now, days, n.hour, 0, true), cut, true
	}
	if at, cut, matched, ok := parseWesternClock(rest, now, days, true, -1); matched {
		return at, cut, ok
	}
	return time.Time{}, "", false
}

// applyHint gives a bare clock the am/pm sense of the word in front of
// it: "저녁 7시" is seven in the evening, and "아침 9시" is nine in the
// morning. hint is the named hour, or -1 when there was no such word.
func applyHint(hour, hint int) int {
	if hint < 0 || hour > 12 {
		return hour
	}
	if hint >= 12 && hour < 12 {
		return hour + 12
	}
	if hint < 12 && hour == 12 {
		return 0
	}
	return hour
}

func parseKoreanClock(rest string, now time.Time, days int, sawDay bool, hint int) (at time.Time, cut string, matched, valid bool) {
	m := koreanClockRe.FindStringSubmatch(rest)
	if m == nil || m[2] == "" {
		return time.Time{}, "", false, false
	}
	hour, _ := strconv.Atoi(m[2])
	raw := hour
	minute := 0
	if m[3] != "" {
		minute, _ = strconv.Atoi(m[3])
	}
	switch m[1] {
	case "오후":
		if hour < 12 {
			hour += 12
		}
	case "오전":
		if hour == 12 {
			hour = 0
		}
	default:
		hour = applyHint(hour, hint)
	}
	if hour > 23 || minute > 59 {
		// Matched the shape of a time and is not one. Reported as a
		// failed parse rather than as "no time here", so "오후 25시
		// deploy" is refused instead of being booked for three in the
		// afternoon with "25시 deploy" as the request.
		return time.Time{}, "", true, false
	}
	ambiguous := m[1] == "" && hint < 0 && raw >= 1 && raw <= 11 && !strings.HasPrefix(m[2], "0")
	return rollForwardHour(now, days, hour, minute, sawDay, ambiguous), rest[len(m[0]):], true, true
}

func parseWesternClock(rest string, now time.Time, days int, sawDay bool, hint int) (at time.Time, cut string, matched, valid bool) {
	m := westernClockRe.FindStringSubmatch(rest)
	// A bare number with no colon and no am/pm is not a time: "3 run the
	// tests" is far more likely to be a typo than a request for three
	// o'clock, and reading it as one books work at a moment nobody chose.
	if m == nil || (m[2] == "" && m[3] == "" && hint < 0) {
		return time.Time{}, "", false, false
	}
	hour, _ := strconv.Atoi(m[1])
	raw := hour
	minute := 0
	if m[2] != "" {
		minute, _ = strconv.Atoi(m[2])
	}
	switch strings.ToLower(m[3]) {
	case "pm":
		if hour < 12 {
			hour += 12
		}
	case "am":
		if hour == 12 {
			hour = 0
		}
	default:
		hour = applyHint(hour, hint)
	}
	if hour > 23 || minute > 59 {
		return time.Time{}, "", true, false
	}
	ambiguous := m[3] == "" && hint < 0 && raw >= 1 && raw <= 11 && !strings.HasPrefix(m[1], "0")
	return rollForwardHour(now, days, hour, minute, sawDay, ambiguous), rest[len(m[0]):], true, true
}

// rollForward builds the moment, and moves it to tomorrow when the clock
// has already gone today and no day was named.
//
// The exception is what makes it right: "내일 아침" with days=1 must stay
// on tomorrow whatever the current time is, and only a time with no day
// attached is allowed to roll.
func rollForward(now time.Time, days, hour, minute int, sawDay bool) time.Time {
	return rollForwardHour(now, days, hour, minute, sawDay, false)
}

// rollForwardHour is rollForward with the twelve-hour question answered.
//
// ambiguous means the clock was a bare 1 to 11 with no 오전/오후, no
// am/pm, no word in front of it and no leading zero. A leading zero is
// the twenty-four-hour clock: "09:00" said in the afternoon is nine
// tomorrow morning, and reading it as nine tonight booked a daily
// "every day at 09:00" for 21:00 every day. "5시까지 끝내줘" said at half past
// four is one of those, and reading it as five in the morning tomorrow
// booked the work nineteen hours after the half hour the person meant.
//
// So both readings are considered and the nearer future one wins, which
// is how a person reads a bare hour: the next five o'clock, not the next
// five o'clock that happens to be a morning. Only when no day was named —
// "내일 9시" is nine on that day and not nine in the evening tonight.
func rollForwardHour(now time.Time, days, hour, minute int, sawDay, ambiguous bool) time.Time {
	on := func(h int) time.Time {
		at := time.Date(now.Year(), now.Month(), now.Day()+days, h, minute, 0, 0, now.Location())
		if !sawDay && !at.After(now) {
			at = at.AddDate(0, 0, 1)
		}
		return at
	}
	at := on(hour)
	if sawDay || !ambiguous || hour < 1 || hour > 11 {
		return at
	}
	if alt := on(hour + 12); alt.Before(at) {
		return alt
	}
	return at
}

// cutPrefixFold is strings.CutPrefix, case-insensitively, after trimming
// the leading space. It returns the remainder with one leading space
// eaten so the next parser starts where a reader would.
func cutPrefixFold(s, prefix string) (string, bool) {
	t := strings.TrimLeft(s, " \t")
	if len(t) < len(prefix) || !strings.EqualFold(t[:len(prefix)], prefix) {
		return "", false
	}
	// An English word ends at a word boundary: "nightly" is not "night"
	// and "ly", nor "an hourly check" "an hour" and "ly check". Korean
	// needs none, since a particle follows a time word directly ("아침에").
	// (Found by review.)
	if last := prefix[len(prefix)-1]; isASCIILetter(last) && len(t) > len(prefix) && isASCIILetter(t[len(prefix)]) {
		return "", false
	}
	return t[len(prefix):], true
}

func isASCIILetter(b byte) bool { return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' }

// Format is how a parsed time is echoed back for confirmation, which is
// the whole reason parsing is allowed to guess at all: a wrong reading is
// caught here, before the work is booked, instead of by the work not
// happening.
func Format(at, now time.Time) string {
	d := at.Sub(now)
	switch {
	case d < time.Minute:
		return at.Format("15:04:05") + " (in under a minute)"
	case d < time.Hour:
		return fmt.Sprintf("%s (in %d minutes)", at.Format("15:04"), int(d.Minutes()))
	case sameDay(at, now):
		return fmt.Sprintf("%s today (in %s)", at.Format("15:04"), roughly(d))
	case sameDay(at, now.AddDate(0, 0, 1)):
		return fmt.Sprintf("%s tomorrow (in %s)", at.Format("15:04"), roughly(d))
	default:
		return fmt.Sprintf("%s (in %s)", at.Format("2006-01-02 15:04"), roughly(d))
	}
}

func sameDay(a, b time.Time) bool {
	y1, m1, d1 := a.Date()
	y2, m2, d2 := b.Date()
	return y1 == y2 && m1 == m2 && d1 == d2
}

func roughly(d time.Duration) string {
	switch {
	case d < time.Hour:
		return fmt.Sprintf("%d minutes", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%.1f hours", d.Hours())
	default:
		return fmt.Sprintf("%.1f days", d.Hours()/24)
	}
}

// ---- what is not a time ----

// vagueWords are the ones people say when they have not decided. They are
// refused by name rather than falling into the generic "could not read a
// time", because the answer is different: this is not a spelling this
// cannot parse, it is a moment nobody has chosen yet.
var vagueWords = []string{
	"나중에", "나중", "이따가", "이따", "곧", "언젠가", "적당히", "알아서",
	"later today", "later on", "later", "soon", "sometime", "in a bit", "shortly", "whenever",
}

// leadingWord reports whether s opens with one of words, matched
// case-insensitively and only at a boundary — so "에러" is not the
// particle "에" and "everything" is not "every".
func leadingWord(s string, words []string) (string, bool) {
	t := strings.TrimSpace(s)
	for _, w := range words {
		if len(t) < len(w) || !strings.EqualFold(t[:len(w)], w) {
			continue
		}
		if boundaryAfter(t, len(w)) {
			return w, true
		}
	}
	return "", false
}

// boundaryAfter reports whether the text ends or turns into something
// other than a letter or digit at i.
//
// A boundary rather than a bare prefix match, and it is the whole
// difference between stripping the particle in "아침에 테스트" and
// mangling "아침 에러 로그": both start with the same two characters and
// only one of them is a particle.
func boundaryAfter(s string, i int) bool {
	if i >= len(s) {
		return true
	}
	r, _ := utf8.DecodeRuneInString(s[i:])
	return !unicode.IsLetter(r) && !unicode.IsDigit(r)
}

// particles are what Korean writes after a time and before the request.
// Longest first, so "에다가" is not read as "에" with "다가" left behind.
var particles = []string{"에다가", "에다", "쯤에", "경에", "까지", "부터", "에", "쯤", "경", "께"}

// stripParticle removes one trailing particle from the front of what is
// left after a time, when it is a particle rather than the first word of
// the request.
func stripParticle(rest string) string {
	t := strings.TrimLeft(rest, " \t")
	for _, p := range particles {
		if strings.HasPrefix(t, p) && boundaryAfter(t, len(p)) {
			return t[len(p):]
		}
	}
	return rest
}

// dayAfterClock reports an English day word at the head of what follows a
// time: "tomorrow", "today", or a weekday with or without "on". Only a
// whole word followed by a space or nothing, so "today's notes" is a
// request. Korean puts the day first, and "9시 오늘 일정 정리" is a
// request about today.
func dayAfterClock(rest string) (string, bool) {
	t := rest
	if cut, ok := cutPrefixFold(t, "on"); ok && strings.HasPrefix(cut, " ") {
		t = cut
	}
	t = strings.TrimLeft(t, " ")
	words := []string{"day after tomorrow", "tomorrow", "today", "tonight", "tmr"}
	for _, d := range weekdays {
		if isASCIILetter(d.word[0]) {
			words = append(words, d.word)
		}
	}
	for _, w := range words {
		if len(t) >= len(w) && strings.EqualFold(t[:len(w)], w) && (len(t) == len(w) || t[len(w)] == ' ') {
			return t[:len(w)], true
		}
	}
	return "", false
}

// ParseTime reads a time expression that is only a time — the window's
// "When" field, where the request is asked for separately.
//
// Parse's own rule that a time with nothing after it is not a schedule is
// exactly wrong here: in two fields, a time with nothing after it is what
// that field is for. So the two entry points differ in one thing and
// share everything else, which is what keeps "내일 아침" meaning the same
// moment whether it was typed at a prompt or into a box.
func ParseTime(text string, now time.Time) (time.Time, Repeat, error) {
	at, rep, rest, err := Parse(strings.TrimSpace(text)+" "+timeOnlyFiller, now)
	if err != nil {
		return time.Time{}, Repeat{}, err
	}
	if strings.TrimSpace(rest) != timeOnlyFiller {
		return time.Time{}, Repeat{}, fmt.Errorf("%q has more in it than a time. Put the request in the other field", strings.TrimSpace(text))
	}
	return at, rep, nil
}

// timeOnlyFiller stands in for the request Parse insists on, so ParseTime
// can reuse it whole rather than growing a second copy of the same rules
// that drifts from it. Chosen to be a word no time expression can end
// with and no particle can eat.
const timeOnlyFiller = "\x00do"
