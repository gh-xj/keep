package store

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // a small machine has no list of time zones
)

// Printed is how every time leaves keep: to the minute, with its offset, in the source's own zone.
const Printed = "2006-01-02T15:04Z07:00"

// ParseSpan reads "30h", "90m", "1d", "2w". "none" is a span that never ends and gives ok=false.
func ParseSpan(s string) (d time.Duration, ok bool, err error) {
	if s == "none" {
		return 0, false, nil
	}
	unit := map[byte]time.Duration{'m': time.Minute, 'h': time.Hour, 'd': 24 * time.Hour, 'w': 7 * 24 * time.Hour}
	if len(s) > 1 {
		if u, known := unit[s[len(s)-1]]; known {
			if n, e := strconv.ParseFloat(s[:len(s)-1], 64); e == nil && n >= 0 && n*float64(u) < 100*366*24*float64(time.Hour) {
				return time.Duration(n * float64(u)), true, nil
			}
		}
	}
	return 0, false, fmt.Errorf("%q is not a length of time; write 90m, 30h, 1d or 2w", s)
}

// parseUnit reads a year, month, day or moment and gives its first instant and the first instant after it.
func parseUnit(s string, zone *time.Location) (from, to time.Time, err error) {
	s = strings.TrimSpace(s)
	for _, l := range []string{time.RFC3339Nano, Printed} {
		if t, e := time.Parse(l, s); e == nil {
			return t, t, nil
		}
	}
	for _, l := range []string{"2006-01-02T15:04:05", "2006-01-02 15:04:05", "2006-01-02T15:04", "2006-01-02 15:04"} {
		if t, e := time.ParseInLocation(l, s, zone); e == nil {
			return t, t, nil
		}
	}
	if t, e := time.ParseInLocation("2006-01-02", s, zone); e == nil {
		return t, t.AddDate(0, 0, 1), nil
	}
	if t, e := time.ParseInLocation("2006-01", s, zone); e == nil {
		return t, t.AddDate(0, 1, 0), nil
	}
	if t, e := time.ParseInLocation("2006", s, zone); e == nil {
		return t, t.AddDate(1, 0, 0), nil
	}
	return from, to, fmt.Errorf("%q is not a date or time; write 2026-03, 2026-03-31 or 2026-03-31T18:00-07:00", s)
}

// ParseMoment reads one point in time; a bare date means its start.
func ParseMoment(s string, zone *time.Location) (time.Time, error) {
	t, _, err := parseUnit(s, zone)
	return t, err
}

// ParsePeriod reads "2026-03" or "2026-03-05..2026-03-31", both ends included.
func ParsePeriod(s string, zone *time.Location) (from, to time.Time, err error) {
	a, b, two := strings.Cut(s, "..")
	from, to, err = parseUnit(a, zone)
	if err == nil && two {
		_, to, err = parseUnit(b, zone)
	}
	if err == nil && to.Before(from) {
		err = fmt.Errorf("%q ends before it starts", s)
	}
	return from, to, err
}

var offsets = func() (out []string) {
	for _, l := range []string{"2006-01-02T15:04:05", "2006-01-02 15:04:05", "2006-01-02T15:04", "2006-01-02 15:04"} {
		for _, z := range []string{"Z07:00", "Z0700", "Z07", " Z07:00", " Z0700", " Z07"} {
			out = append(out, l+z)
		}
	}
	return out
}()

// itemTime reads the time field of a row: unix seconds, milliseconds or microseconds, or a written time.
func itemTime(raw string, zone *time.Location) (time.Time, bool) {
	s := strings.Trim(raw, `"`)
	if strings.Contains(s, `\`) {
		_ = json.Unmarshal([]byte(raw), &s)
	}
	if n, err := strconv.ParseFloat(s, 64); err == nil && len(s) >= 9 {
		switch {
		case n >= 1e14 && n < 1e17:
			return time.UnixMicro(int64(n)), true
		case n >= 1e11 && n < 1e14:
			return time.UnixMilli(int64(n)), true
		case n >= 1e8 && n < 1e11:
			return time.UnixMilli(int64(n * 1000)), true
		}
		return time.Time{}, false
	}
	t, _, err := parseUnit(s, zone)
	if err != nil && len(s) >= 19 {
		// With an offset in digits there is one way to read it. PST or CST is several places, and 12/11 two days; see inItsZone.
		for _, l := range offsets {
			if t, err := time.Parse(l, s); err == nil {
				return t, true
			}
		}
	}
	if err != nil {
		if t, ok := inItsZone(s, zone); ok {
			return t, true
		}
	}
	return t, err == nil && !strings.HasPrefix(raw, "{") && len(s) >= 10
}

var zoneName = regexp.MustCompile(`^(.{16,}) ([A-Z]{3,5})$`)

// inItsZone reads "2026-12-25 17:06:00 PST" where that is what the zone of the source itself is called at that moment. Then
// there is no second way to read it; under any other name there is.
func inItsZone(s string, zone *time.Location) (time.Time, bool) {
	m := zoneName.FindStringSubmatch(s)
	if m == nil {
		return time.Time{}, false
	}
	wall, _, err := parseUnit(m[1], time.UTC)
	t, _, err2 := parseUnit(m[1], zone)
	if err != nil || err2 != nil {
		return time.Time{}, false
	}
	for _, by := range []time.Duration{0, time.Hour, -time.Hour} { // the hour that comes twice has two names
		c := t.Add(by).In(zone)
		if name, _ := c.Zone(); name == m[2] && c.Format("2006-01-02T15:04:05.999999999") == wall.Format("2006-01-02T15:04:05.999999999") {
			return c, true
		}
	}
	return time.Time{}, false
}

// Localtime is a link to the zone of this machine. The tests put their own in its place.
var Localtime = "/etc/localtime"

// localZone is the name behind /etc/localtime; $TZ is ignored because it goes stale.
func localZone() string {
	if p, err := os.Readlink(Localtime); err == nil {
		if _, name, ok := strings.Cut(p, "zoneinfo/"); ok {
			return name
		}
	}
	return "UTC"
}

// local is a moment as said of this source: in its zone.
func (s *Source) local(t time.Time) *time.Time {
	t = t.In(s.Loc)
	return &t
}
