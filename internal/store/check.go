package store

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"gopkg.in/yaml.v3"
)

// Report is what check found in one source. Each problem is one line that changes only when the problem does.
type Report struct {
	Name     string
	Folder   string // of a .keep that is not on the list
	Problems []Problem
	Notes    []string
	Hints    []string // what to write where, for whoever repairs it
	Next     time.Time
	Known    int     // holes that source.yaml explains
	Source   *Source `json:"-"`
	LastLook time.Time
	Oldest   time.Time
	Newest   time.Time // rows: the newest item; files: the end of the newest period covered
	Arrivals int
	Items    int
	Bytes    int64
	InPart   time.Time // the newest look, when nobody has looked at all of it yet
	Unread   int       // large files that were not read this time
	Since    string    // the day since which each of those was read, "" when one never was
	Checked  time.Time // when all this was found
	Away     int       // of these, not looked at: the disk is not attached, or it cannot be read
	Blind    bool      // nothing of it could be looked at
	Cloud    int       // arrivals whose record is only in the cloud, where this program cannot read it
	Unseen   int       // files of these that nothing here says anything about, so they were not compared
	Early    bool      // something is only noted because it may still be on its way
	Coming   int       // arrivals of other computers that are not here whole yet
	NotRead  int       // files that cannot be read now, for a reason that passes
	Why      []string  // those reasons
}

func (r *Report) note(f string, a ...any) { r.Notes = append(r.Notes, fmt.Sprintf(f, a...)) }

type span struct{ from, to time.Time }

// CheckAll looks at the given sources, or at every one, and never stops at the first bad one.
// full reads every byte; otherwise large files are read again after a month.
func (h *Home) CheckAll(names []string, full bool) (out []*Report, err error) {
	return h.each(names, 1, func(name string) *Report { return h.look(name, full) })
}

// each goes through the sources, so many at a time; the reports come in the order of the names.
func (h *Home) each(names []string, atOnce int, look func(name string) *Report) (out []*Report, err error) {
	said := map[string]bool{} // folders of which it is a problem already that they are not on the list
	if len(names) == 0 {
		if names, err = h.Names(); err != nil {
			return nil, err
		}
		loose := h.loose()
		listed, _, _ := h.list()
		for _, n := range h.unlisted() {
			at := resolved(filepath.Join(h.Root, n))
			if slices.ContainsFunc(loose, func(l Loose) bool { return l.Err == nil && l.Folder == at }) {
				continue // said below, with its folder
			}
			r := &Report{Name: n, Checked: h.Now()}
			r.add(NotListed, "it is not in the list of sources, so nobody checks it; declare it again to put it back")
			r.Hints = append(append(r.Hints, h.putBack(n)), h.Finder().Went(n, "check")...)
			out = append(out, r)
		}
		if _, err := h.nearest(); err != nil {
			r := &Report{Name: "here", Checked: h.Now()}
			if u := (unusable{}); errors.As(err, &u) {
				if r.blind(u.error); u.name == "" { // or the report of that name says it, below
					r.Hints = append(r.Hints, u.do...)
				}
			} else {
				r.blind(err)
			}
			out = append(out, r)
		}
		for _, l := range loose {
			said[l.Folder] = true
			r := &Report{Name: cmp.Or(l.Name, filepath.Base(l.Folder)), Folder: l.Folder, Checked: h.Now()}
			if l.Err != nil {
				r.Blind = true
				r.add(Unreadable, "nobody can say whether there is a .keep in %s: %s", l.Folder, oneLine(l.Err))
			} else if l.Stray > 0 {
				p := r.add(NotListed, "%s is in a linked git work tree and holds arrivals, which nobody checks and git worktree remove deletes: %d", l.Folder, l.Stray)
				p.Count = l.Stray
				// Not "store them again, then delete": what is stored again has a new record, and the old one alone says when and from where.
				r.Hints = append(r.Hints, "before that work tree is removed, move "+filepath.Join(l.Folder, "arrivals")+" to a place outside of it that stays, and keep it: beside the files, the record.json of each arrival there is the only place that says when they were read and where they are from. To have the files in the project too, store them again from that place, with --taken and --note as the record.json has them")
			} else {
				r.add(NotListed, "%s is not in the list of sources, so nobody checks it", l.Folder)
				line := "cd " + ShellWord(filepath.Dir(l.Folder)) + " && keep declare --here"
				if s, err := readSource(l.Folder); err == nil && listed[s.Name] != "" {
					// A copy, or a second checkout: under the name of the first, the line is refused, and names the rules of the other. The
					// folder for large files that its rules name is that of the first one too.
					large := ""
					if s.Large != nil {
						large = " and a folder of its own for large files (at, under large:, in the same file), with copies of those that it has"
					}
					r.Hints = append(r.Hints, fmt.Sprintf("it is called %s, and the list has a source of that name already, in %s. Each of the two has arrivals of its own. If this one is a copy or a second checkout of that one, move it to where look-in does not look. If it is a project of its own, give it a name of its own first (name: in %s)%s, then: %s",
						s.Name, listed[s.Name], s.yaml(), large, line))
				} else {
					r.Hints = append(r.Hints, "to put it there: "+line)
				}
			}
			out = append(out, r)
		}
	}
	found, places, done := make([]*Report, len(names)), make(chan bool, atOnce), sync.WaitGroup{}
	for i, n := range names {
		places <- true
		done.Go(func() {
			found[i] = look(n)
			if s := found[i].Source; s != nil && s.project && !said[resolved(s.Folder)] && !h.listed(n) { // not written down with the rest: the list is no part of the source
				found[i].note("it is not on the list of this computer, so a check from another folder does not see it. To put it there: cd %s && keep declare --here", ShellWord(filepath.Dir(s.Folder)))
			}
			<-places
		})
	}
	done.Wait()
	return append(out, found...), nil
}

func (h *Home) check(name string, full bool) *Report {
	r := &Report{Name: name, Checked: h.Now()}
	s, err := h.Open(name)
	if err != nil {
		r.blind(err)
		if errors.Is(err, errGone) || errors.Is(err, errEmpty) {
			folders, _ := h.folders()
			r.Hints = append(append(r.Hints, h.toDo(name, folders[name])...), h.Finder().Went(name, "check")...)
		}
		if folders, _ := h.folders(); isProject(folders[name]) {
			if is, err := readSource(folders[name]); err == nil && is.Name != name {
				r.Hints = append(r.Hints, h.renamed(name, is))
			}
		}
		if errors.As(err, new(ErrUndeclared)) {
			r.Hints = append(append(r.Hints, h.OffList(name)...), h.Finder().Went(name, "check")...)
			if text := h.Finder().NotASource(name); text != "" && len(r.Hints) == 0 {
				r.Hints = append(r.Hints, text)
			}
		}
		return r
	}
	r.Source = s
	all, bad, err := s.load()
	if err != nil {
		r.Blind = true
		r.add(Unreadable, "its arrivals cannot be read")
		return r
	}
	strays, broken := 0, map[int]bool{}
	for _, p := range bad {
		broken[p.arrival] = true
		if p.arrival == 0 {
			strays++
		} else if s.voided(p.arrival) {
			r.note("arrival %d is void, and %s", p.arrival, p.text)
		} else {
			r.add(Altered, "arrival %d: %s", p.arrival, p.text).Arrival = p.arrival
			if h := s.listAgain(p.arrival); h != "" {
				r.Hints = append(r.Hints, h)
			}
		}
	}
	if strays > 0 {
		r.foreign("something in arrivals/ was not put there by keep", strays)
		r.Hints = append(r.Hints, "in "+s.arrivalsDir()+" belong only folders that are called by a number, as keep makes them. One may be an arrival that was renamed: then give it its number again. Move the rest out of it")
	}
	r.Arrivals = len(all)
	for _, a := range all {
		switch {
		case a.newer && a.void:
			r.note("arrival %d is void, and stored by a newer keep", a.Arrival)
		case a.newer:
			r.add(NewerFormat, "arrival %d is stored by a newer keep; update this one", a.Arrival).Arrival = a.Arrival
			r.Blind = true
		}
	}
	h.checkFiles(s, r, all, broken, full)
	if r.Cloud > 0 && !slices.ContainsFunc(all, (*arrival).whole) {
		r.Blind = true
		r.add(Unreadable, "%d of its arrivals are only in the cloud, and this program cannot read them; nothing says that they are lost", r.Cloud)
		return r
	}
	if r.Coming > 0 && !slices.ContainsFunc(all, (*arrival).whole) { // as after git clone, or git clean
		r.Blind = true
		r.add(Unreadable, "not one of its %d arrivals is here whole. Is it still being synced? Then wait. git does not bring them: get arrivals/ from a copy", r.Coming)
		return r
	}
	if r.Blind {
		r.note("only the files of the other arrivals were looked at; periods, silences and marks were not")
		return r
	}
	s.checkDeclaration(r, all, h.Now())
	s.checkZone(r, all)
	s.checkDoubts(r, all, h.Now())
	h.checkWas(s, r, all)
	h.checkUnasked(s, r, append(all[:len(all):len(all)], s.clouded...))
	s.checkLooks(r, all)
	s.checkOwed(r, all, bad)
	s.checkSilence(r, all, h.Now())
	return r
}

// foreign says that something is where only keep puts anything. How many is said from the second on, or it would come in unseen
// behind the first.
func (r *Report) foreign(text string, n int) {
	if n > 1 {
		text = fmt.Sprintf("%s: %d", text, n)
	}
	r.add(Foreign, "%s", text).Count = n
}

func oneLine(err error) string { return strings.Join(strings.Fields(err.Error()), " ") }

// checkFiles compares the disk with the records: missing, changed and extra files, missing arrivals, plain text in git.
func (h *Home) checkFiles(s *Source, r *Report, all []*arrival, broken map[int]bool, full bool) {
	lost, void := s.missing(all)
	for _, n := range lost {
		r.add(Lost, "arrival %d is missing", n).Arrival = n
		r.Hints = append(r.Hints, fmt.Sprintf("put arrivals/%s back from a copy; if it is lost for good, add under void: in %s:  - {arrival: %d, why: \"...\"}", number(n), s.yaml(), n))
	}
	for _, n := range void {
		r.note("arrival %d is void and no longer there", n)
	}
	r.Cloud = len(s.cloud)
	r.Coming = len(s.coming) - r.Cloud
	links, unread := 0, map[string]bool{}
	behind := map[string]int{}  // a folder that large files are still in, by their links, while the rules name another -> how many
	have := map[string]string{} // place relative to arrivals/ -> hash as found
	var places []string
	looked := append(all[:len(all):len(all)], s.clouded...)
	rest := h.rest(s, r, looked, full)
	var forgot error
	told := false
	for _, a := range looked {
		// Known names are asked for one by one, because some disks give a name back in another spelling.
		missing, changed, there := 0, 0, 0
		var unreadable error
		for rel, want := range a.sums {
			at := number(a.Arrival) + "/" + rel
			if _, err := os.Lstat(filepath.Join(a.dir, filepath.FromSlash(rel))); err == nil {
				there++
			} else if !s.outside[at] { // a link can be made again
				missing++
				continue
			}
			p := s.kept(at)
			info, err := os.Stat(p)
			why := s.away(at)
			// Not of a void arrival: its link may have been taken away with a login (SECURITY.md), and this line would bring it back.
			if to, _ := os.Readlink(filepath.Join(a.dir, filepath.FromSlash(rel))); !a.void && s.outside[at] && s.Large != nil && s.Large.At != elsewhere && to != p {
				if _, still := os.Stat(to); err == nil {
					links++ // only these can be made again: where the rules say, a file is
				} else if old, found := strings.CutSuffix(to, filepath.Join(string(filepath.Separator), "arrivals", filepath.FromSlash(at))); found && still == nil && why == "" {
					behind[old]++
				}
			}
			if err != nil && why == "" {
				missing++
				continue
			}
			if why != "" && (err != nil || !full) {
				r.passes(why)
				have[at], unread[at] = want, true
				continue
			}
			r.Bytes += info.Size()
			skip, big := rest[at]
			if skip {
				have[at] = want
				continue
			}
			sum, err := hashFile(p)
			if big {
				now := read{h.today(), stamp(info)}
				if sum != want {
					now.day = damaged
				}
				if err := h.remember(s, at, now); err != nil && forgot == nil {
					forgot = err
				}
			}
			if err != nil && why != "" {
				r.passes(why)
				have[at], unread[at] = want, true
				continue
			}
			if err != nil {
				unreadable = err
				continue
			}
			have[at] = sum
			if sum != want {
				changed++
			}
		}
		onDisk := 0
		err := filepath.WalkDir(a.dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			rel, _ := filepath.Rel(a.dir, p)
			if !s.project || rel != "SHA256SUMS" { // there the hashes are meant to be in git
				places = append(places, p)
			}
			if _, known := a.sums[slash(rel)]; known || !litter(d.Name()) && slash(rel) != "record.json" && slash(rel) != "SHA256SUMS" {
				onDisk++
			}
			return nil
		})
		err = errors.Join(err, unreadable)
		extra := onDisk - there
		if a.part {
			extra = 0 // nobody can say
		}
		if a.newer {
			continue // what it should hold is for that keep to say
		}
		if a.void {
			if err != nil || missing+changed+extra > 0 {
				r.note("arrival %d is void, and its files are no longer what was stored", a.Arrival)
			}
			continue
		}
		if a.part {
			r.Unseen += onDisk - there
		}
		if err != nil {
			r.add(Unreadable, "arrival %d: some of its files cannot be read", a.Arrival).Arrival = a.Arrival
		}
		for _, c := range []struct {
			n    int
			code Code
			text string
		}{{missing, Lost, "missing"}, {changed, Altered, "changed"}, {extra, Foreign, "not put there by keep"}} {
			if c.n > 0 {
				p := r.add(c.code, "arrival %d: files %s: %d", a.Arrival, c.text, c.n)
				p.Arrival, p.Count = a.Arrival, c.n
				if c.code == Foreign && !told && missing+changed == 0 && !broken[a.Arrival] { // else it may be an original // once, for they often come together
					told = true
					r.Hints = append(r.Hints, fmt.Sprintf("in %s belong only record.json, SHA256SUMS and the files that SHA256SUMS lists: move the rest out of it", a.dir))
				}
			}
		}
	}
	unsaid := map[string]bool{} // large files of which no rule says where they are
	for _, a := range looked {
		for _, m := range a.Set {
			if m.Outside && !a.void && s.Large == nil && !s.apart {
				unsaid[m.At] = true
			}
		}
	}
	if n := len(unsaid); n > 0 {
		r.add(BadDeclaration, "files were stored outside of the project: %d, and there is no large: line in %s that says where", n, filepath.Base(s.yaml())).Count = n
		// The whole line, and where it goes: "large: none" by itself, added to the list, declares a source called large.
		r.Hints = append(r.Hints, "put the large: line back into "+s.yaml()+"; on a computer that does not have them, write this in "+h.List+" in place of the line "+s.Name+":   "+elsewhereLine(s))
	}
	if links > 0 {
		r.note("links to large files that lead elsewhere than the rules say: %d; this makes them again: cd %s && keep declare --here", links, ShellWord(filepath.Dir(s.Folder)))
	}
	for _, old := range slices.Sorted(maps.Keys(behind)) {
		r.Hints = append(r.Hints, fmt.Sprintf("large files that are not below %s, where at: says, and are still below %s, where their links lead: %d. Copy each to the same place below %s, or write the at: of before back into %s",
			s.Large.At, old, behind[old], filepath.Join(s.Large.At, "arrivals"), s.yaml()))
	}
	for _, left := range s.leftOver() {
		r.note("%s", left)
	}
	why := r.Why
	if !s.project { // its own files may stay where they are for as long as they like
		clear(unread)
		why = nil
	}
	for n := range s.cloud {
		if !s.voided(n) {
			unread[number(n)+"/record.json"] = true
		}
	}
	if r.Cloud > 0 && !slices.Contains(why, cloudOnly) {
		why = append(why[:len(why):len(why)], cloudOnly)
	}
	if late, err := h.unreadFor(s, unread); err != nil {
		r.cannotRemember(err)
	} else if late > 0 {
		r.add(NotRead, "files that could not be read for more than %d days: %d (%s)", passes, late, strings.Join(why, "; ")).Count = late
		r.Hints = append(r.Hints, "attach the disk; what is only in the cloud is fetched and read by keep check "+s.Name+" --full")
	}
	if forgot != nil {
		r.cannotRemember(forgot)
	}
	for _, n := range s.edited(all) {
		r.add(Altered, "arrival %d: its record was changed", n).Arrival = n
	}
	if top := s.tops(all)[s.own]; s.lastNumber < top && top > s.own*perComputer {
		r.add(LastBehind, ".last is gone or behind, so a lost newest arrival would not show; the next put writes it again")
	}
	s.checkMoved(r, looked)
	if n := s.ahead(all); n > 0 {
		r.add(NoSuchArrival, "%s has a line for arrival %d, which does not exist", filepath.Base(s.yaml()), n).Arrival = n
	}
	for _, a := range all {
		gone := 0
		set := a.Set
		if a.Run != nil && a.Run.Script != nil && a.Run.Script.At != "" {
			set = append(set[:len(set):len(set)], Member{At: a.Run.Script.At, SHA256: a.Run.Script.SHA256})
		}
		for _, m := range set {
			from, _, _ := strings.Cut(m.At, "/")
			n, _ := strconv.Atoi(from)
			if have[m.At] == "" && s.cloud[n] && n != a.Arrival {
				have[m.At] = s.asFound(m.At, m.SHA256)
			}
			if have[m.At] != m.SHA256 && n != a.Arrival && (s.cloud[n] || !s.coming[n]) {
				gone++
			}
		}
		if gone > 0 && !a.void {
			p := r.add(Lost, "arrival %d: files it shares with an earlier arrival are missing or changed: %d", a.Arrival, gone)
			p.Arrival, p.Count = a.Arrival, gone
		}
	}
	if left, err := os.ReadDir(s.Folder); err == nil {
		var strays []string
		for _, e := range left {
			if !litter(e.Name()) && !s.belongs(e.Name()) {
				strays = append(strays, e.Name())
			}
		}
		if len(strays) > 0 {
			r.foreign("something in its folder was not put there by keep", len(strays))
			r.Hints = append(r.Hints, s.whereTo(strays)...)
		}
	}
	if n, err := s.inPlainGit(places); err != nil {
		r.add(GitUnknown, "%s", err)
	} else if n > 0 {
		if r.add(PlainInGit, "git would hold its files in plain text"); s.project {
			r.Hints = append(r.Hints, s.outOfGit())
		}
	} else if s.project && s.noGit == "" {
		if line := s.notInGit(looked); line != "" { // no count: it would be another line each day
			r.note("there are lists of hashes that are not in git after more than a day. git clean -fd deletes them, and then latest refuses. To add them: %s", line)
		}
	}
	if s.project {
		if outer := submoduleOf(s.Folder); outer != "" {
			r.note("it is in a git submodule of %s: git submodule deinit deletes the originals. Copy them before that", outer)
		}
	}
	if s.noGit != "" {
		r.note("%s", s.noGit)
	}
	var far []string
	if s.Outside() != "" {
		for at := range s.outside {
			far = append(far, s.kept(at))
		}
	}
	if n, err := inPlainGit(s.Outside(), far); err != nil {
		r.add(GitUnknown, "%s", err)
	} else if n > 0 {
		r.add(PlainInGit, "git would hold its large files in plain text")
		r.Hints = append(r.Hints, s.largeOutOfGit())
	}
}

// whereTo says what to do with what keep did not put into the folder of a source.
func (s *Source) whereTo(strays []string) (out []string) {
	if !s.project { // the names may be somebody's
		// put refuses a file that lies in this folder, so "or hand it over" was no second way: out first, in any case.
		return []string{fmt.Sprintf("in %s keep has only %s, arrivals, .last, .lock and .incoming: move the rest out of it. What of it is to be kept is handed over after that, from where it was moved to: keep put %s FILE", s.Folder, sourceFile, s.Name)}
	}
	copies := func(name string) bool {
		return strings.Contains(name, "config") && (strings.Contains(name, ".yaml") || strings.Contains(name, ".yml"))
	}
	for _, n := range strays[:min(len(strays), 3)] {
		text := "not put there by keep: " + filepath.Join(s.Folder, n) + ". "
		if copies(n) { // nothing that is said here may put the copy in the place of the rules: it is the older text as often as not
			text += "Most likely a second copy of config.yaml, left by an editor or by two computers that changed it at once. What an editor leaves is the older text, so it does not go in the place of config.yaml: add to config.yaml by hand what only the copy has and is still meant, then move the copy out of .keep. What differs: diff " + ShellWord(s.yaml()) + " " + ShellWord(filepath.Join(s.Folder, n))
		} else {
			text += "Move it out of .keep: git does not get it here. A note on this .keep can stand in its README.md, which keep does not write again and git has. "
			if to := filepath.Join(filepath.Dir(s.Folder), n); notThere(lstat(to)) { // mv writes over what has that name, and -n is for whoever comes in between
				text += "For example into the folder around it, where nothing is called so: mv -n " + ShellWord(filepath.Join(s.Folder, n)) + " " + ShellWord(to)
			} else {
				text += "Not into the folder around it as it is called: " + to + " is there, and mv would write over it"
			}
		}
		out = append(out, text)
	}
	return out
}

// elsewhereLine is the line of the list of sources that says of a project that this computer has none of its large files.
func elsewhereLine(s *Source) string {
	word := func(v string) *yaml.Node { return &yaml.Node{Kind: yaml.ScalarNode, Value: v} }
	b, err := yaml.Marshal(&yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{word(s.Name),
		{Kind: yaml.MappingNode, Style: yaml.FlowStyle, Content: []*yaml.Node{word("folder"), word(s.Folder), word("large"), word(elsewhere)}}}})
	if err != nil {
		return s.Name + ": {folder: ..., large: " + elsewhere + "}"
	}
	return strings.TrimSpace(string(b))
}

func lstat(p string) error {
	_, err := os.Lstat(p)
	return err
}

// listAgain gives the line that writes a list of files again that is gone, as after git clean, or "". The hash in the record
// proves the new one, so whatever else was changed rings as before.
func (s *Source) listAgain(arrival int) string {
	dir := filepath.Join(s.arrivalsDir(), number(arrival))
	if _, err := os.Lstat(filepath.Join(dir, "record.json")); err != nil {
		return ""
	}
	if _, err := os.Lstat(filepath.Join(dir, "SHA256SUMS")); !notThere(err) {
		return ""
	}
	return fmt.Sprintf("SHA256SUMS of arrival %d is gone. If git has it, take it from there; if not, this writes it again, and check then proves it by the record: "+
		`(cd %s && find files seen saw.txt \( -type f -o -type l \) ! -name .DS_Store -exec shasum -a 256 {} + 2>/dev/null | LC_ALL=C sort -k2 > SHA256SUMS)`, arrival, ShellWord(dir))
}

// checkMoved says when nothing vouches for the newest arrival that was moved in. keep does not write .last-1000, so no put mends
// it. What a later record names in `after` cannot be lost unseen, only changed.
func (s *Source) checkMoved(r *Report, all []*arrival) {
	if !s.project {
		return
	}
	var top *arrival
	newest, named := 0, 0
	for _, a := range all {
		if s.computer(a.Arrival) == movedIn && a.Arrival > newest {
			top, newest = a, a.Arrival
		}
		for _, n := range a.After {
			if s.computer(n) == movedIn {
				named = max(named, n)
			}
		}
	}
	name := fmt.Sprintf(".last-%d", movedIn)
	file := filepath.Join(s.Folder, name)
	_, err := os.Lstat(file)
	last := s.others[movedIn]
	switch {
	case top == nil && (err != nil || last.number > 0): // nothing was ever moved in, or it is missing, which is said
		return
	case max(last.number, named) > newest || last.number == newest && last.sum != "":
		return
	}
	is := "behind"
	if err != nil {
		is = "gone"
	} else if last.number == 0 || last.number == newest {
		is = "damaged"
	}
	unseen := "if the newest arrival that was moved in were lost, that would not show"
	if named == newest && top != nil {
		unseen = "if the record of the newest arrival that was moved in were changed, that would not show"
	}
	if last.number == 0 && s.onlyCloud(file) {
		r.Early = true
		r.note("%s is only in the cloud, and this program cannot read it: %s", name, unseen)
		return
	}
	if top != nil && is != "damaged" {
		if i, err := os.Stat(top.dir); err == nil && s.young(i.ModTime()) {
			r.Early = true
			r.note("%s is %s, or not here yet: %s", name, is, unseen)
			return
		}
	}
	if text := name + " is " + is + ": " + unseen; named == newest && top != nil {
		r.note("%s", text)
	} else {
		r.add(LastBehind, "%s", text)
	}
	if top == nil {
		r.Hints = append(r.Hints, "no arrival that was moved in is here. If there never was one, delete "+file+"; if there was, put it back from a copy")
	} else if top.raw != nil {
		r.Hints = append(r.Hints, fmt.Sprintf("compare with a copy, or with the source it came from: if no arrival after %[1]d was lost and the record of %[1]d is unchanged, write it again: echo %[1]d %[2]s > %[3]s", newest, hash(top.raw), ShellWord(file)))
	}
}

// checkZone notes rules whose days are other days on another computer, which nobody would see: no zone at all, or Local.
func (s *Source) checkZone(r *Report, all []*arrival) {
	var said struct{ Zone string }
	if b, err := os.ReadFile(s.yaml()); err != nil || yaml.Unmarshal(b, &said) != nil || said.Zone != "" && said.Zone != "Local" {
		return
	}
	zone := localZone()
	for _, a := range slices.Backward(all) {
		if z := a.Declared.Zone; z != "" && z != "Local" {
			zone = z
			break
		}
	}
	r.note("%s names no zone, so its days begin and end by the computer that is asked. Add the line zone: %s, which is that of %s", filepath.Base(s.yaml()), zone, map[bool]string{true: "its newest arrival", false: "this computer"}[len(all) > 0])
}

// checkDeclaration finds a declaration that was loosened after data came in, without a date and a reason.
func (s *Source) checkDeclaration(r *Report, all []*arrival, now time.Time) {
	// A line counts when it leads from what was in force then and has a day that has come;
	// the last one has to lead to what is in force now.
	explained := func(what, is, was string) bool {
		from, to := false, false
		for _, c := range s.Changed {
			if on, _ := ParseMoment(c.On, s.Loc); c.What == what && !on.After(now) {
				from, to = from || c.From == was, to || c.To == is
			}
		}
		return from && to
	}
	looser := func(now, was string) bool {
		a, aEnds, _ := ParseSpan(now)
		b, bEnds, err := ParseSpan(was)
		return err == nil && bEnds && (!aEnds || a > b)
	}
	type field struct {
		what, now string
		was       func(Declared) string
		bad       func(now, was string) bool
	}
	differs := func(now, was string) bool { return now != was }
	for _, c := range s.Changed {
		r.note("%s was changed from %s to %s on %s: %s", c.What, c.From, c.To, c.On, c.Why)
	}
	for _, a := range all {
		if a.raw != nil && a.Declared.Kind != s.Kind {
			r.add(KindChanged, "kind went from %s to %s; that cannot change, declare a new source instead", a.Declared.Kind, s.Kind)
			return
		}
	}
	for _, f := range []field{
		{"every", s.Every, func(d Declared) string { return d.Every }, looser},
		{"due", s.declared().due(), s.dueThen, looser},
		{"quiet", s.Quiet, func(d Declared) string { return d.Quiet }, func(now, was string) bool {
			if s.Kind == Files && was == "" { // it was not allowed at all
				return now != ""
			}
			return looser(now, was) && (s.Kind == Rows || now != "")
		}},
		{"from", s.From, func(d Declared) string { return d.From }, func(now, was string) bool {
			if now == "" || now == was {
				return false
			}
			a, _ := ParseMoment(now, s.Loc)
			b, err := ParseMoment(was, s.Loc)
			return was == "" || err != nil || a.After(b)
		}},
		{"id", strings.Join(s.ID, ","), func(d Declared) string { return strings.Join(d.ID, ",") }, differs},
		{"time", s.Time, func(d Declared) string { return d.Time }, differs},
	} {
		for _, a := range all {
			if a.raw == nil {
				continue
			}
			if was := f.was(a.Declared); f.bad(f.now, was) && !explained(f.what, orNone(f.now), orNone(was)) {
				r.add(UnexplainedChange, "%s went from %s to %s without a changed line that says when and why", f.what, orNone(was), orNone(f.now))
				r.Hints = append(r.Hints, fmt.Sprintf("if that was meant, add under changed: in %s:  - {what: %s, from: %q, to: %q, on: %s, why: \"...\"}", s.yaml(), f.what, orNone(was), f.now, now.In(s.Loc).Format(time.DateOnly)))
				break
			}
		}
	}
	if s.Kind == Rows && s.Quiet == "none" {
		r.note("quiet is none: a silence of any length passes")
	}
	if s.Due == "none" {
		r.note("due is none: what is missing at the end is not reported")
	}
}

func orNone(s string) string {
	if s == "" {
		return "none"
	}
	return s
}

func (s *Source) checkDoubts(r *Report, all []*arrival, now time.Time) {
	small := s.shrinks(all)
	mark := func(a *arrival, what string, n int) {
		p := r.add(Marked, "arrival %d is marked: %s", a.Arrival, what)
		if p.Arrival, p.Count = a.Arrival, n; n > 0 {
			p.Text += fmt.Sprintf(": %d", n)
		}
		r.Hints = append(r.Hints, fmt.Sprintf("if that is right after all, add under explained: in %s:  - {arrival: %d, why: \"...\"}   if it is wrong, add under void: the same line", s.yaml(), a.Arrival))
	}
	for _, a := range all {
		if a.void || a.raw == nil {
			continue
		}
		n := 0 // a file that stays small is one problem, said where it began
		for _, m := range a.Set {
			if e := small[memberOf{a.Arrival, m.Path}]; e != nil && e.first == a.Arrival && !e.fine {
				n++
			}
		}
		if n > 0 {
			mark(a, doubts[shrunk], n)
		}
		if s.explains(a.Arrival) {
			continue
		}
		if a.Put.After(now.Add(5 * time.Minute)) {
			mark(a, "it was stored later than now, so the clock was wrong then or is now", 0)
		}
		for _, d := range a.Doubts {
			if d.Code != shrunk {
				mark(a, d.Text(), d.Count)
			}
		}
	}
}

func (s *Source) yaml() string { return declarationOf(s.Folder) }

// Yaml is the file with the declaration.
func (s *Source) Yaml() string { return s.yaml() }

// contents counts what there is and gives the stretches of time it speaks of.
func (s *Source) contents(r *Report, all []*arrival) (had []span) {
	if s.Kind == Rows {
		lost, shared := 0, 0
		for _, o := range objects(all) {
			past, _, n, _ := s.history(all, o, false) // damage was reported by checkFiles
			lost += n
			items := map[string]bool{}
			for _, p := range past {
				if !slices.Equal(p.from.Declared.ID, s.ID) && !s.explains(p.from.Arrival) {
					shared += differing(p.rows)
				}
				for _, w := range p.rows {
					items[w.id] = true
					if !w.whole || w.at.After(p.from.latestItem()) {
						continue
					}
					if w.at.After(r.Newest) {
						r.Newest = w.at
					}
					if !p.from.Partial { // one chat read alone does not show that the others were
						had = append(had, span{w.at, w.at})
					}
				}
			}
			r.Items += len(items)
		}
		if lost > 0 && len(r.Problems) == 0 {
			r.add(Lost, "rows that were seen again are no longer there: %d", lost).Count = lost
		}
		if shared > 0 {
			r.add(IDNotUnique, "id is now %s, and different rows share one: %d; latest gives only one of each", strings.Join(s.ID, ","), shared).Count = shared
		}
	} else {
		had = s.covering(all)
		r.Items = len(s.current(all))
	}
	for _, x := range had {
		if x.to.After(r.Newest) {
			r.Newest = x.to
		}
	}
	if len(had) > 0 {
		sort.Slice(had, func(i, j int) bool { return had[i].from.Before(had[j].from) })
		r.Oldest = had[0].from
	}
	return had
}

// checkSilence tells three silences apart: nobody looked, a look failed in part, and the source itself has a hole.
// slack is how far an explained line may be beside what it explains.
const slack = 2 * time.Hour

func (s *Source) checkSilence(r *Report, all []*arrival, now time.Time) {
	order := inOrder(all)
	var look *arrival
	failed := map[string]bool{}
	for _, a := range order {
		if !a.Partial {
			look, failed = a, map[string]bool{}
		}
		for _, f := range a.Failed {
			failed[f] = true
		}
	}
	had, nothing := s.contents(r, all), s.nothings(all)
	if look == nil {
		if s.Every != "none" {
			r.add(NotLooked, "nobody has looked yet")
		}
		if len(order) > 0 {
			r.InPart = order[len(order)-1].Taken
		}
		return
	}
	r.LastLook = look.Taken
	s.checkOverdue(r, all, now)
	if len(failed) > 0 {
		r.add(PartsNotRead, "the last look could not read all parts; parts not read: %d", len(failed)).Count = len(failed)
		r.Hints = append(r.Hints, fmt.Sprintf("which parts: failed in %s", filepath.Join(look.dir, "record.json")))
	}

	allowed := func(x span, last bool) time.Duration { // the longest stretch without anything that is still normal
		quiet, rings, _ := ParseSpan(s.quietAt(x.to))
		if s.Kind == Files {
			// Periods follow each other. 23h: a day when clocks change.
			if quiet, rings = 23*time.Hour-1, true; last {
				quiet, rings, _ = ParseSpan(s.declared().due())
			}
		}
		if !rings {
			return 1 << 62
		}
		return quiet
	}
	if s.Kind == Files {
		for _, a := range all { // files without a period: there is nothing to miss
			if len(had)+len(nothing) == 0 && !a.void && !a.Run.Failed() && len(a.Set) > 0 && a.Covers == "" {
				return
			}
		}
	}
	start := order[0].Taken
	if len(had) > 0 {
		start = had[0].from
	}
	for _, x := range nothing {
		if x.from.Before(start) {
			start = x.from
		}
	}
	if s.From != "" {
		if start, _ = ParseMoment(s.From, s.Loc); start.After(look.Taken) {
			r.add(FromTooLate, "from is later than the last look, so nothing is checked")
		}
	}
	raw := holes(append(spans(nothing), had...), start, look.Taken, allowed)
	var long []span
	for _, x := range onlySaid(had, nothing, start) {
		if s.tooLong(x) {
			long = append(long, span{x.from, x.end})
		}
	}
	anew := s.restarts(had, nothing, start)
	had = append(had, anew...)
	filled := slices.Clone(had)
	for _, e := range s.Explained {
		if e.Arrival > 0 {
			continue
		}
		from, to, _ := ParsePeriod(e.From+".."+e.To, s.Loc)
		touches, fits, inside := false, slices.Contains(anew, span{from, to}), false
		for _, x := range raw {
			if from.Before(x.to) && to.After(x.from) {
				touches = true
				fits = fits || !from.Before(x.from.Add(-slack)) && !to.After(x.to.Add(slack))
			}
		}
		for _, x := range long {
			if from.Before(x.to) && to.After(x.from) {
				touches = true
				inside = inside || !from.Before(x.from.Add(-slack)) && !to.After(x.to.Add(slack))
			}
		}
		switch {
		case fits:
			filled = append(filled, span{from, to})
			r.Known++
			r.Notes = append(r.Notes, fmt.Sprintf("known hole from %s to %s: %s", e.From, e.To, e.Why))
		case inside:
			r.note("the explained line from %s to %s is for a part in the middle of a time when only \"nothing\" was said, and does not explain the rest", e.From, e.To)
		case touches:
			why := "write one line per hole"
			if len(nothing) > 0 {
				why = "or a time for which something came since; write one line per hole, as long as that is"
			}
			s.during(r.add(ExplainedTooWide, "the explained line from %s to %s covers more than one hole; %s", e.From, e.To, why), span{from, to})
		default:
			r.Notes = append(r.Notes, fmt.Sprintf("the explained line from %s to %s matches no hole any more", e.From, e.To))
		}
	}
	s.checkNothing(r, had, onlySaid(had, nothing, start))
	for _, x := range holes(append(spans(nothing), filled...), start, look.Taken, allowed) {
		from, to := s.showPeriod(x)
		open := x.to.Equal(look.Taken)
		code, word, why := Silent, "silent", " (quiet "+s.quietAt(x.to)+")"
		if s.Kind == Files {
			code, word, why = NoData, "no data", ""
			if open {
				from, _ = s.showPeriod(span{x.from, x.from})
				if why = " (every " + s.Every + ")"; s.Due != "" {
					why = " (due " + s.Due + ")"
				}
			}
		}
		if open {
			r.add(code, "%s from %s until now%s", word, from, why).From = x.from
			continue
		}
		s.during(r.add(code, "%s from %s to %s%s", word, from, to, why), x)
		if len(r.Hints) < 3 {
			r.Hints = append(r.Hints, fmt.Sprintf("if the hole cannot be filled and you know why, add under explained: in %s:  - {from: %q, to: %q, why: \"...\"}", s.yaml(), from, to))
		}
	}
}

// checkOverdue says when somebody has to look again, and that nobody did.
func (s *Source) checkOverdue(r *Report, all []*arrival, now time.Time) {
	if every, rings, _ := ParseSpan(s.Every); rings {
		if r.Next = r.LastLook.Add(every); now.After(r.Next) {
			r.add(NotLooked, "nobody looked since %s (every %s)", s.show(r.LastLook), s.Every).From = r.LastLook
			if slices.ContainsFunc(all, func(a *arrival) bool { return !a.void && !a.Partial && a.Put.After(r.Next) }) {
				none := " --covers none"
				if s.Kind == Rows {
					none = ""
				}
				r.Hints = append(r.Hints, fmt.Sprintf("something was handed over since, but it had been read before that (--taken), so it says nothing about now. Look, and put what is there; or, if there is nothing new:  keep put %s --nothing%s", s.Name, none))
			}
		}
	}
}

// show prints a moment in the zone of the source; a period of whole days is printed as days, both included.
func (s *Source) show(t time.Time) string { return t.In(s.Loc).Format(Printed) }

func (s *Source) wholeDays(x span) bool {
	midnight := func(t time.Time) bool { return t.In(s.Loc).Format("150405.000") == "000000.000" }
	return midnight(x.from) && midnight(x.to)
}

func (s *Source) showPeriod(x span) (from, to string) {
	a, b := x.from.In(s.Loc), x.to.In(s.Loc)
	if s.wholeDays(x) {
		return a.Format(time.DateOnly), b.AddDate(0, 0, -1).Format(time.DateOnly)
	}
	return s.show(a), s.show(b)
}

// holes gives the stretches between start and end that are longer than allowed; last is the one still open.
func holes(had []span, start, end time.Time, allowed func(x span, last bool) time.Duration) (out []span) {
	had = append([]span(nil), had...)
	sort.Slice(had, func(i, j int) bool { return had[i].from.Before(had[j].from) })
	at := start
	for _, x := range had {
		if gap := (span{at, x.from}); x.from.Sub(at) > allowed(gap, false) {
			out = append(out, gap)
		}
		if x.to.After(at) {
			at = x.to
		}
	}
	if gap := (span{at, end}); end.Sub(at) > allowed(gap, true) {
		out = append(out, gap)
	}
	return out
}

// quietAt gives the longest normal silence that was declared for that moment: a changed line holds
// from its day on, so allowing more today does not erase what was a hole last month.
func (s *Source) quietAt(t time.Time) string {
	type change struct {
		on   time.Time
		from string
	}
	var lines []change
	for _, c := range s.Changed {
		if c.What == "quiet" {
			on, _ := ParseMoment(c.On, s.Loc)
			lines = append(lines, change{on, c.From})
		}
	}
	sort.SliceStable(lines, func(i, j int) bool { return lines[i].on.After(lines[j].on) })
	quiet := s.Quiet
	for _, c := range lines {
		if !t.Before(c.on) {
			break
		}
		quiet = c.from
	}
	return quiet
}
