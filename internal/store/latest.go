package store

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"syscall"
	"time"

	"gopkg.in/yaml.v3"
)

// shrink is one event: a file that came back small, and stayed so for as long as it was handed over
// with the same bytes. Explaining one of its arrivals settles this event and no later one.
type shrink struct {
	sum   string
	first int
	fine  bool
}

type memberOf struct {
	arrival int
	path    string
}

func (s *Source) shrinks(all []*arrival) map[memberOf]*shrink {
	out, open := map[memberOf]*shrink{}, map[string]*shrink{}
	for a, m := range membersInOrder(all) {
		if a.Run.Failed() {
			continue // it says nothing about what is at the source
		}
		if !m.Shrunk {
			delete(open, m.Path)
			continue
		}
		e := open[m.Path]
		if e == nil || e.sum != m.SHA256 {
			e = &shrink{sum: m.SHA256, first: a.Arrival}
			open[m.Path] = e
		}
		e.fine = e.fine || s.explains(a.Arrival)
		out[memberOf{a.Arrival, m.Path}] = e
	}
	return out
}

// explains says that source.yaml accepts a marked arrival.
func (s *Source) explains(arrival int) bool {
	return slices.ContainsFunc(s.Explained, func(e Explained) bool { return e.Arrival == arrival })
}

// sound says that an arrival is not what a failed command printed, or that source.yaml accepts it.
func (s *Source) sound(a *arrival) bool { return !a.Run.Failed() || s.explains(a.Arrival) }

type kept struct {
	Member
	by *arrival
}

// current gives every file once, by path, as last read; a doubtful version is passed over.
// A file that is no longer at the source is still here: that is what it was kept for.
func (s *Source) current(all []*arrival) map[string]kept {
	small := s.shrinks(all)
	now := map[string]kept{}
	for a, m := range membersInOrder(all) {
		// What a failed command printed stands in only where there is nothing better.
		// Under failed/ one that was handed over is no better than a later run.
		if had, ok := now[m.Path]; ok && s.sound(had.by) && !s.sound(a) && !(strings.HasPrefix(m.Path, failedFolder+"/") && had.by.Notes[failedNote] != "") {
			continue
		}
		if e := small[memberOf{a.Arrival, m.Path}]; e == nil || e.fine {
			now[m.Path] = kept{m, a}
		}
	}
	return now
}

// LatestOptions says what of a source is wanted; nothing given means the list of what there is.
type LatestOptions struct {
	Object string // one file or object, or with a / at its end everything in that folder
	To     string // an empty folder that gets it all
	Since  int    // only what came in, or came in a newer version, after this arrival
	Cite   bool   // entries in place of content, for a single file or row and for all rows of an object
}

// Entry is one file or object in the list of what there is.
type Entry struct {
	Name       string            `json:"name"`
	Ref        string            `json:"ref,omitempty"`
	Bytes      int64             `json:"bytes,omitempty"`
	Modified   *time.Time        `json:"modified,omitempty"`
	Arrival    int               `json:"arrival"` // the newest one that brought something of it
	Taken      time.Time         `json:"taken"`
	By         string            `json:"by,omitempty"`
	Notes      map[string]string `json:"notes,omitempty"`
	Origin     string            `json:"origin,omitempty"`
	Downloaded []string          `json:"downloaded_from,omitempty"`
	Run        *Run              `json:"run,omitempty"` // the command that printed it

	Same string `json:"same_bytes_failed,omitempty"` // it was handed over by itself, and all that is known of its bytes is a command that failed like this

	ScriptOf string `json:"script_of,omitempty"` // it was run, and this is what it printed

	TakenFrom string `json:"taken_from,omitempty"` // file: nobody said when it was read, that is the time of the file; or perhaps file

	line []byte // of a row
}

// Failure says how the command failed that printed it, or "".
func (e *Entry) Failure() string { return cmp.Or(failure(e.Run, e.Notes), e.Same) }

// onlyFailed gives, by hash, how the command failed that printed bytes which came from nowhere else: under another name they are
// no better. They are once they were there before it, a command that went well printed them, or explained says that it was an answer.
func (s *Source) onlyFailed(all []*arrival) map[string]string {
	bad, good := map[string]string{}, map[string]bool{}
	for _, a := range all {
		for _, m := range a.Set {
			how := failure(a.Run, a.Notes)
			switch {
			case a.void || m.Bytes == 0 || good[m.SHA256]:
			case how != "" && !s.explains(a.Arrival):
				bad[m.SHA256] = cmp.Or(bad[m.SHA256], how)
			case how != "" || a.Run != nil || bad[m.SHA256] == "":
				good[m.SHA256] = true
				delete(bad, m.SHA256)
			}
		}
	}
	return bad
}

type Latest struct {
	List           []Entry
	Warning        string // what is current may be known better on another computer
	Newest         int    // the newest arrival; give it to Since next time
	Objects, Items int
	Left           int       // lines that are not JSON, which a reader cannot use
	Failed         []string  // files that were printed by a command that failed, and there is nothing better
	Since          string    // what was asked for has failed since, and that was handed over
	Passed         int       // files whose newest version is doubtful, so an older one was given
	Dated          int       // of so many files the date is only the time of the file itself
	Perhaps        int       // and of so many perhaps
	Day            time.Time // that of the last one of them
}

func (l *Latest) date(from string, at time.Time) {
	switch from {
	case byFile:
		l.Dated, l.Day = l.Dated+1, at
	case perhaps:
		l.Perhaps, l.Day = l.Perhaps+1, at
	}
}

// Latest gives the current state of a source: one object to w, everything into an empty folder,
// or, with neither, the list of what there is.
func (h *Home) Latest(name string, o LatestOptions, w io.Writer) (l Latest, err error) {
	object, folder, to := o.Object, "", o.To
	if strings.HasSuffix(object, "/") {
		object, folder = "", object
	}
	s, err := h.Open(name)
	if errors.Is(err, errGone) {
		where := h.Finder().there(name, o.Object)
		if where == "" {
			where = strings.Join(h.Finder().Went(name, "latest"), ". ")
		}
		return l, ErrUnreached{fmt.Errorf("%s: %w. What to do: keep check %s%s", name, errGone, name, after(where))}
	}
	if err != nil {
		return l, err
	}
	if s.project && o.Since > 0 {
		return l, ErrUsage{"--since counts the arrivals of one computer, and several computers store into " + name + "; leave it out"}
	}
	all, bad, err := s.load()
	if err != nil {
		return l, ErrUnreached{err}
	}
	if err := s.understood(all); err != nil {
		return l, err
	}
	why, others := s.troubles(all, bad)
	if others != "" {
		l.Warning = others + ", so something newer may have been stored there"
	}
	if why != "" {
		return l, fmt.Errorf("%s, so what is current is not known; run keep check", why)
	}
	if to != "" {
		if left, err := os.ReadDir(to); err == nil && len(left) > 0 {
			return l, fmt.Errorf("%s is not empty", to)
		}
		if to, err = filepath.Abs(to); err != nil {
			return l, err
		}
		if strings.HasPrefix(to+"/", s.Folder+"/") {
			return l, errors.New("that is inside the folder of the source")
		}
		if err := os.MkdirAll(to, 0o700); err != nil {
			return l, err
		}
	}
	l.Newest = s.lastNumber
	if len(all) > 0 {
		l.Newest = max(l.Newest, all[len(all)-1].Arrival)
	}
	if o.Since < 0 || o.Since > l.Newest {
		return l, ErrUsage{fmt.Sprintf("--since %d: the newest arrival is %d", o.Since, l.Newest)}
	}
	before, known := s.asOf(all, o.Since) // what whoever asks had then; and what of that still counts:
	counts := slices.DeleteFunc(slices.Clone(all), func(a *arrival) bool { return a.Arrival > o.Since })
	if gone := voidSince(all, known); len(gone) > 0 {
		l.Warning = joined(l.Warning, fmt.Sprintf("arrivals that became void after arrival %d came in: %s; what you got from them does not count any more", o.Since, strings.Join(gone, ", ")))
	}
	put := func(name string, from io.Reader) error {
		if to == "" {
			_, err := io.Copy(w, from)
			return err
		}
		p := filepath.Join(to, filepath.FromSlash(name))
		err := os.MkdirAll(filepath.Dir(p), 0o700)
		if err == nil {
			err = writeFrom(p, from, 0o600)
		}
		if err != nil && !errors.Is(err, syscall.ENOSPC) {
			err = fmt.Errorf("%s cannot stand next to the others: two names are one name on this disk, or it was a file once and a folder later (%w). Take it by itself; %s is not complete", name, err, to)
		}
		return err
	}
	if s.isRow(all, o.Object) {
		if to != "" {
			return l, ErrUsage{"--to is for everything or for a folder; leave it out and redirect the output"}
		}
		rows, err := s.rowCalled(all, o.Object)
		for _, e := range rows {
			if e.Arrival <= o.Since {
				continue
			}
			if o.Cite {
				l.List = append(l.List, e)
			} else if _, err := w.Write(append(e.line[:len(e.line):len(e.line)], '\n')); err != nil {
				return l, err
			}
		}
		return l, err
	}
	found, moved, notes := false, h.Finder(), []string{}
	list := (object == "" || o.Cite && s.Kind == Files) && to == ""
	if s.Kind == Files {
		now, failed := s.current(all), s.onlyFailed(all)
		then, left := map[string]kept{}, map[string]kept{} // what was current when that arrival was the newest: an older version may be so again
		if o.Since > 0 {
			then, left = before.current(known), s.current(counts)
		}
		at := map[string]*arrival{}
		newest := map[string]Member{}
		for _, a := range all {
			at[number(a.Arrival)] = a
		}
		for _, m := range membersInOrder(all) {
			newest[m.Path] = m
		}
		paths := make([]string, 0, len(now))
		for p := range now {
			paths = append(paths, p)
		}
		asked := func(p string) bool {
			return object != "" && p == object || folder != "" && strings.HasPrefix(p, folder)
		}
		if ran := newestScripts(all); o.Object != "" && !slices.ContainsFunc(paths, asked) { // only for whoever asks for them by name
			for p, k := range ran {
				if asked(p) {
					now[p], newest[p] = k, k.Member
					paths = append(paths, p)
				}
			}
		}
		sort.Strings(paths)
		for _, path := range paths {
			m := now[path]
			n, p, _ := strings.Cut(m.At, "/")
			came := firstWith(all, path, m.SHA256)
			script := came == nil
			if script {
				came = m.by
			}
			if object != "" && path != object || !strings.HasPrefix(path, folder) {
				continue
			}
			found = true
			if note := moved.movedNote(s.Name, path, m); note != "" && !script { // also when nothing came in here since
				notes = append(notes, note)
			}
			if script && came.Arrival <= o.Since || !script && o.Since > 0 && then[path].SHA256 == m.SHA256 && left[path].SHA256 == m.SHA256 {
				continue
			}
			if !script {
				l.date(came.dated(), came.readName(path).In(s.Loc))
			}
			own := failure(came.Run, came.Notes)
			if how := cmp.Or(own, failed[m.SHA256]); how != "" && !script {
				l.Failed = append(l.Failed, fmt.Sprintf("(%s): %s", how, path))
			}
			if k, ok := now[failedFolder+"/"+path]; ok && path == object && later(all, k.by, m.by) {
				if how := failure(k.by.Run, k.by.Notes); how != "" {
					l.Since = fmt.Sprintf("a command for it has failed since (%s); what it printed is kept as %s", how, k.Path)
				}
			}
			if newest[path].SHA256 != m.SHA256 { // said of a list too: its lines cite an older version
				l.Passed++
			}
			if list && script {
				l.List = append(l.List, s.scriptEntry(m))
				continue
			}
			if list {
				e := s.entry(came, path, m.SHA256)
				if own == "" {
					e.Same = failed[m.SHA256]
				}
				l.List = append(l.List, e)
				continue
			}
			if at[n] == nil || at[n].sums[p] != m.SHA256 {
				return l, s.notThere(m.At)
			}
			if err := h.handOn(s, at[n], p, m.Member, func(r io.Reader) error { return put(path, r) }); err != nil {
				return l, err
			}
			if at := came.ownTime(path, m.Member); to != "" && !at.IsZero() {
				if err := os.Chtimes(filepath.Join(to, filepath.FromSlash(path)), at, at); err != nil {
					return l, err
				}
			}
			l.Objects++
		}
		if n := len(notes); n > 0 {
			if l.Warning = joined(l.Warning, notes[0]); n > 1 {
				l.Warning += fmt.Sprintf("; the same for %d more", n-1)
			}
		}
		if found && folder != "" {
			if like := spelt(now, folder); len(like) > 0 {
				l.Warning = joined(l.Warning, "not in this: what differs from it only in spelling: "+strings.Join(like, ", "))
			}
		}
		l.Warning = joined(l.Warning, moved.beside(s.Name, o.Object, now))
	} else {
		since, cite := o.Since, o.Cite
		for _, o := range objects(all) {
			if object != "" && o != object || !strings.HasPrefix(o, folder) {
				continue
			}
			e, touched, gone := Entry{Name: o}, 0, false
			for _, a := range all {
				has, seen := a.sums[rowsPath(o)] != "", a.sums[seenPath(o)] != ""
				if a.void {
					gone = gone || has
					continue
				}
				if has || seen {
					touched = a.Arrival
				}
				// What was only seen again brings it too, when the arrival that had it first is void.
				if has || seen && gone {
					gone = false
					e.Arrival, e.Taken, e.TakenFrom, e.By, e.Notes = a.Arrival, a.Taken.In(s.Loc), a.dated(), a.By, a.Notes
				}
			}
			if e.Arrival == 0 { // all of it is void
				continue
			}
			found = true
			if touched <= since && !slices.ContainsFunc(known, func(a *arrival) bool {
				return a.void != s.voided(a.Arrival) && (a.sums[rowsPath(o)] != "" || a.sums[seenPath(o)] != "")
			}) {
				continue
			}
			var past []reading
			var rows []row
			left := 0
			if !list || since > 0 {
				if past, err = s.allOf(all, o); err != nil {
					return l, errors.Join(err, h.found(s, "", 0))
				}
				rows, left = currentRows(past)
			}
			if since > 0 {
				before := map[string]int{} // what was current then, by both: an older version may be so again
				for _, then := range [][]*arrival{known, counts} {
					past, err := s.allOf(then, o)
					if err != nil {
						return l, err
					}
					for was, _ := currentRows(past); len(was) > 0; was = was[1:] {
						before[string(was[0].line)]++
					}
				}
				rows = slices.DeleteFunc(rows, func(r row) bool { return before[string(r.line)] == 2 })
				if len(rows) == 0 && (list || to != "") && (e.Arrival <= since || left == 0) { // looked at again, and nothing is new
					continue
				}
			}
			l.date(e.TakenFrom, e.Taken)
			if list {
				l.List = append(l.List, e)
				continue
			}
			if cite {
				l.List, l.Left = s.rowEntries(o, slices.DeleteFunc(rows, func(r row) bool { return r.fields() == nil }), past), left
				continue
			}
			var b []byte
			for _, r := range rows {
				b = append(append(b, r.line...), '\n')
			}
			if err := put(o+rowsExt, bytes.NewReader(b)); err != nil {
				return l, err
			}
			l.Objects++
			l.Items += len(rows)
			l.Left += left
		}
	}
	if o.Object != "" && !found {
		if k, ok := s.current(all)[failedFolder+"/"+o.Object]; ok && s.Kind == Files {
			if how := failure(k.by.Run, k.by.Notes); how != "" {
				return l, ErrUnreached{fmt.Errorf("%s holds nothing called %q: a command for it failed (%s). What it printed: keep latest %s '%s'", s.Name, o.Object, how, s.Name, strings.ReplaceAll(k.Path, "'", `'\''`))}
			}
		}
		return l, ErrUnreached{fmt.Errorf("%s holds nothing called %q; keep latest %s lists what there is%s%s%s", s.Name, o.Object, s.Name, s.alike(all, o.Object), s.onlyVoid(all, o.Object), after(joined(moved.there(s.Name, o.Object), l.Warning)))}
	}
	return l, nil
}

// onlyVoid says that what was asked for is there, in an arrival that somebody made void, or gives "".
func (s *Source) onlyVoid(all []*arrival, asked string) string {
	for _, a := range slices.Backward(all) {
		has := s.Kind == Rows && a.sums[rowsPath(asked)] != "" || slices.ContainsFunc(a.Set, func(m Member) bool {
			return m.Path == asked || strings.HasSuffix(asked, "/") && strings.HasPrefix(m.Path, asked)
		})
		if !a.void || !has {
			continue
		}
		for _, v := range s.Void {
			if v.Arrival == a.Arrival {
				return fmt.Sprintf("; arrival %d has it, which %s calls void: %s", a.Arrival, filepath.Base(s.yaml()), v.Why)
			}
		}
	}
	return ""
}

// after puts a note behind an error.
func after(note string) string {
	if note == "" {
		return ""
	}
	return ". " + note
}

// asOf gives the arrivals up to one, and the declaration, as they were before the next: what was void then, and explained, stands
// in the declaration that was written down with them. Without such a text it is taken to be as now.
func (s *Source) asOf(all []*arrival, n int) (*Source, []*arrival) {
	was, then := *s, []*arrival{}
	for _, a := range all {
		if a.Arrival <= n {
			c := *a
			then = append(then, &c)
		}
	}
	var d Source
	if text := lastDeclaration(then); text != "" && yaml.Unmarshal([]byte(text), &d) == nil {
		was.Void, was.Explained = d.Void, d.Explained
		for _, a := range then {
			a.void = was.voided(a.Arrival)
		}
	}
	return &was, then
}

// voidSince gives those that are void now and were not then.
func voidSince(all, then []*arrival) (out []string) {
	now := map[int]bool{}
	for _, a := range all {
		now[a.Arrival] = a.void
	}
	for _, a := range then {
		if now[a.Arrival] && !a.void {
			out = append(out, fmt.Sprint(a.Arrival))
		}
	}
	return out
}

func joined(a, b string) string { return strings.TrimSuffix(strings.TrimPrefix(a+"; "+b, "; "), "; ") }

// later says that one arrival was read after another one.
func later(all []*arrival, a, b *arrival) bool {
	order := inOrder(all)
	return slices.Index(order, a) > slices.Index(order, b)
}

// firstWith gives the arrival that first brought these bytes under this name, or nil. One of a command
// that failed counts only when no other has them.
func firstWith(all []*arrival, path, sum string) (failed *arrival) {
	for _, a := range all {
		for _, m := range a.Set {
			if a.void || m.Path != path || !strings.HasPrefix(m.SHA256, sum) {
				continue
			}
			if !a.Run.Failed() {
				return a
			}
			if failed == nil {
				failed = a
			}
		}
	}
	return failed
}

func (s *Source) entry(a *arrival, path, sum string) Entry {
	e := Entry{Name: path, Arrival: a.Arrival, Taken: a.readName(path).In(s.Loc), TakenFrom: a.dated(), By: a.By, Notes: a.Notes, Run: a.Run}
	for _, m := range a.Set {
		if m.Path == path {
			e.Ref, e.Bytes, e.Modified, e.Origin, e.Downloaded = reference(s.Name, path, m.SHA256), m.Bytes, s.local(m.Modified), m.Origin, m.Loaded
			if len(m.Notes) > 0 {
				e.Notes = map[string]string{}
				maps.Copy(e.Notes, a.Notes)
				maps.Copy(e.Notes, m.Notes)
			}
		}
	}
	return e
}

// handOn gives the bytes of a kept file. It reads them twice: once before the first byte is handed on,
// because damaged bytes must not leave, and once more while they are, because they may change under it.
func (h *Home) handOn(s *Source, a *arrival, path string, m Member, to func(io.Reader) error) error {
	at := number(a.Arrival) + "/" + path
	kept := s.kept(at)
	if sum, err := hashFile(kept); err != nil || sum != m.SHA256 {
		if why := s.away(at); err != nil && why != "" {
			return ErrNotHere{fmt.Errorf("%s keeps it, but it cannot be read now: %s", s.Name, why)}
		}
		return errors.Join(errDamaged(a.Arrival), h.found(s, m.At, m.Bytes))
	}
	f, err := os.Open(kept)
	if err != nil {
		return err
	}
	defer f.Close()
	sum := sha256.New()
	if err := to(io.TeeReader(f, sum)); err != nil {
		return err
	}
	if hex.EncodeToString(sum.Sum(nil)) != m.SHA256 {
		return errors.Join(fmt.Errorf("arrival %d: a kept file was changed while it was read; throw away what you got and run keep check", a.Arrival), h.found(s, m.At, m.Bytes))
	}
	return nil
}

// currentRows gives every item once, as last read, ordered by when it happened.
func currentRows(past []reading) (out []row, left int) {
	place, broken := map[string]int{}, map[string]bool{}
	for _, p := range past {
		for _, r := range p.rows {
			if !r.json {
				broken[r.id] = true
				continue
			}
			if i, ok := place[r.id]; ok {
				out[i] = r
				continue
			}
			place[r.id] = len(out)
			out = append(out, r)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].at.Before(out[j].at) })
	return out, len(broken)
}

// spelt gives the folders that differ from this one, or from one above it, only in spelling. Somebody may have meant both.
func spelt(now map[string]kept, folder string) (out []string) {
	in, asked := map[string]int{}, strings.Split(strings.TrimSuffix(folder, "/"), "/")
	for p := range now {
		if parts := strings.Split(p, "/"); len(parts) > len(asked) {
			if f := strings.Join(parts[:len(asked)], "/") + "/"; f != folder && fold(f) == fold(folder) {
				in[f]++
			}
		}
	}
	for _, f := range slices.Sorted(maps.Keys(in)) {
		out = append(out, fmt.Sprintf("%s (%d files)", f, in[f]))
	}
	return out
}

// alike names what has the same last name in another folder, or differs only in spelling: ledger/W-0090/ was asked for, and
// there is finance/W-0090/, or ledger/w0090/. It knows nothing about what a name means.
func (s *Source) alike(all []*arrival, asked string) string {
	last := func(p string) string { return fold(p[strings.LastIndexByte(p, '/')+1:]) }
	name, folder := strings.CutSuffix(asked, "/")
	if name = last(name); name == "" {
		return ""
	}
	paths := objects(slices.DeleteFunc(slices.Clone(all), func(a *arrival) bool { return a.void }))
	if s.Kind == Files {
		seen := map[string]bool{}
		for p := range s.current(all) {
			seen[p] = true
		}
		paths = slices.Sorted(maps.Keys(seen))
	}
	in := map[string]int{}
	for _, p := range paths {
		if last(p) == name && !folder {
			in[p]++
		}
		for i := strings.LastIndexByte(p, '/'); i > 0; i = strings.LastIndexByte(p[:i], '/') {
			if last(p[:i]) == name {
				in[p[:i+1]]++
			}
		}
	}
	var out []string
	for _, p := range slices.Sorted(maps.Keys(in)) {
		if strings.HasSuffix(p, "/") {
			p += fmt.Sprintf(" (%d files)", in[p])
		}
		out = append(out, p)
	}
	if s.Kind == Files { // or the folder that it would be in
		now := s.current(all)
		for i := strings.LastIndexByte(strings.TrimSuffix(asked, "/"), '/'); len(out) == 0 && i > 0; i = strings.LastIndexByte(asked[:i], '/') {
			out = spelt(now, asked[:i+1])
		}
	}
	if len(out) == 0 {
		return ""
	}
	more := ""
	if n := len(out) - 5; n > 0 {
		out, more = out[:5], fmt.Sprintf(" and %d more", n)
	}
	return "; there is: " + strings.Join(out, ", ") + more
}
