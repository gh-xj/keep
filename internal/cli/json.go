package cli

import (
	"strings"
	"time"

	"github.com/gh-xj/keep/internal/store"
)

// The names below are a contract (INV-26, docs/format.md): add new ones, never rename one or give it
// another meaning. null is "there is none" or "not known", and every name is always there.
type sourceJSON struct {
	Source     string        `json:"source"`
	Kind       *string       `json:"kind"`
	Who        *string       `json:"who"`
	Folder     *string       `json:"folder"`
	Every      *string       `json:"every"`
	Due        *string       `json:"due"`
	Quiet      *string       `json:"quiet"`
	LastLook   *string       `json:"last_look"`
	PartLook   *string       `json:"part_look"`
	NextLook   *string       `json:"next_look"`
	Oldest     *string       `json:"oldest"`
	Newest     *string       `json:"newest"`
	Items      *int          `json:"items"`
	Arrivals   *int          `json:"arrivals"`
	Bytes      *int64        `json:"bytes"`
	KnownHoles *int          `json:"known_holes"`
	Problems   []problemJSON `json:"problems"`
	Notes      []string      `json:"notes"`
	Hints      []string      `json:"hints"`
	Checked    string        `json:"checked"`
	InProject  bool          `json:"in_project"`
	Outside    *string       `json:"outside"`
	NotRead    int           `json:"not_read"`
	Stays      *string       `json:"stays"`
}

type problemJSON struct {
	Code    store.Code `json:"code"`
	Text    string     `json:"text"`
	From    *string    `json:"from,omitempty"`
	To      *string    `json:"to,omitempty"`
	Arrival int        `json:"arrival,omitempty"`
	Count   int        `json:"count,omitempty"`
}

func (g *cli) reports(rs []*store.Report) error {
	for _, r := range rs {
		if err := g.json(asJSON(r)); err != nil {
			return err
		}
	}
	return nil
}

func asJSON(r *store.Report) sourceJSON {
	zone := time.Local
	if r.Source != nil {
		zone = r.Source.Loc
	}
	at := func(t time.Time) *string {
		if t.IsZero() {
			return nil
		}
		s := t.In(zone).Format(time.RFC3339)
		return &s
	}
	text := func(s string) *string {
		if s == "" {
			return nil
		}
		return &s
	}
	j := sourceJSON{Source: r.Name, Checked: *at(r.Checked), Problems: []problemJSON{}, Notes: noteLines(r, true), Hints: hintLines(r)}
	for _, p := range r.Problems {
		j.Problems = append(j.Problems, problemJSON{p.Code, problemLine(r, p), at(p.From), at(p.To), p.Arrival, p.Count})
	}
	if s := r.Source; s != nil {
		j.Kind, j.Who, j.Folder, j.Every, j.Due, j.Quiet = &s.Kind, &s.Who, &s.Folder, &s.Every, text(s.Due), text(s.Quiet)
	}
	if s := r.Source; s != nil {
		j.InProject, j.Outside, j.Stays = s.InProject(), text(s.Outside()), text(s.Stays)
	} else if r.Folder != "" {
		j.InProject, j.Folder = true, &r.Folder
	}
	j.NotRead = r.NotRead
	if r.Source != nil && !r.Blind {
		j.LastLook, j.PartLook, j.NextLook, j.Oldest = at(r.LastLook), at(r.InPart), at(r.Next), at(r.Oldest)
		if !r.Newest.IsZero() {
			j.Newest = at(lastMoment(r))
		}
		j.Items, j.Arrivals, j.Bytes, j.KnownHoles = &r.Items, &r.Arrivals, &r.Bytes, &r.Known
	}
	return j
}

func problemLine(r *store.Report, p store.Problem) string { return r.Name + ": " + p.Text }

// noteLines leaves out what was not read, or is not here yet, where the ok line says it.
func noteLines(r *store.Report, withUnread bool) []string {
	out := []string{}
	for _, n := range r.Notes {
		out = append(out, r.Name+": note: "+n)
	}
	if n := notRead(r); withUnread && n != "" {
		out = append(out, r.Name+": note: "+n)
	}
	if u := unread(r); withUnread && u != "" {
		out = append(out, r.Name+": note: "+strings.TrimPrefix(u, "; "))
	}
	return out
}

func hintLines(r *store.Report) []string {
	out := []string{}
	for _, h := range r.Hints {
		out = append(out, r.Name+": "+h)
	}
	return out
}

// verdict is the exit code of check. 1 says that every source was looked at, so one that could not be weighs more.
func verdict(rs []*store.Report) (code int) {
	for _, r := range rs {
		if r.Blind {
			return exitUnreached
		}
		if len(r.Problems) > 0 {
			code = exitProblem
		}
	}
	return code
}
