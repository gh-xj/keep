package store

import (
	"fmt"
	"time"
)

// due says how long after the end of a period the next one may take to arrive. Without a due of its own a
// source is held to every and a day: the statement of a month comes after the month, and somebody looks by then.
func (d Declared) due() string {
	every, rings, _ := ParseSpan(d.Every)
	switch {
	case d.Due != "":
		return d.Due
	case !rings:
		return "none"
	}
	return fmt.Sprintf("%gd", (every+24*time.Hour).Hours()/24)
}

// dueThen is what an earlier declaration allowed, for comparing. While neither has a due, a longer every is
// said once, as every.
func (s *Source) dueThen(d Declared) string {
	if d.Due == "" && s.Due == "" {
		return s.declared().due()
	}
	return d.due()
}
