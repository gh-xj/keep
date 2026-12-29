package store

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"os"
	"path"
	"slices"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// A folder of a source may have moved into a project. Finder.now is the one place that says where an old name is there: for sure,
// in one of several places, or nowhere that anybody knows. Whatever stores asks when it is not sure, and whatever reads says so.

// claim is what a project says of where its files were before: the was of its config.yaml, and the was of each file in its records.
type claim struct {
	project string
	was     []string             // SOURCE/FOLDER
	files   map[string]string    // SOURCE/NAME of a file as it was -> as it is
	folders map[string]*evidence // of a folder as it was, failed/ left out, what the files in it say
	unread  bool                 // the project cannot be read now
	blind   bool                 // and nobody can say what moved there
}

// evidence is where the files below one folder went, when they kept their place in it.
type evidence struct {
	to    map[string]map[string]bool // where the folder would be now -> what in it says so: files and folders right below it
	other bool                       // something below it was filed by itself, or renamed
}

// spot is one place where an old name may be.
type spot struct {
	project, name string
	from          string // the was line that says so, or ""
	exact         bool   // a record says it of that very file
	left          bool   // the records speak of files of that was line, and not of this one: it may have been left out
	part          bool   // no was line says it: files beside it are there, and nobody said that the rest is
}

// whatMoved is said without the name of a file: check prints it too.
func whatMoved(was, source string) string {
	if was != "" {
		return was
	}
	return "part of " + source
}

// whereabouts is the answer for one old name.
type whereabouts struct {
	in   []spot
	sure bool
}

// certain says that a was line and the records lead to one place.
func (p whereabouts) certain() bool { return p.sure && len(p.in) == 1 }

// claims gives them all. A project that cannot be read now stops nothing: the old name goes on answering without it.
func (f *Finder) claims() []*claim {
	if f.moves != nil {
		return f.moves
	}
	f.moves = []*claim{}
	folders, _ := f.home.folders()
	for _, n := range slices.Sorted(maps.Keys(folders)) {
		if !isProject(folders[n]) {
			continue
		}
		c := &claim{project: n}
		s, err := f.home.Open(n)
		if err != nil {
			was, sure := f.home.wasOnce(n, folders[n])
			c.was, c.unread, c.blind = was, true, !sure
			f.moves = append(f.moves, c)
			continue
		}
		c.was = s.Was
		// Only what was moved in has old names, and most projects have nothing of the kind.
		moved, err := movedArrivals(s)
		if err == nil && len(s.Was) == 0 && !moved {
			continue
		}
		x, err2 := f.shelf(n)
		if err = errors.Join(err, err2); err == nil {
			c.read(x.all)
		}
		if len(s.Was) == 0 && (err != nil || len(x.all) == 0 && !x.whole) { // only the records can say what moved there
			c.unread, c.blind = true, true
		}
		f.moves = append(f.moves, c)
	}
	return f.moves
}

func movedArrivals(s *Source) (bool, error) {
	there, err := os.ReadDir(s.arrivalsDir())
	if notThere(err) {
		return false, nil
	}
	return slices.ContainsFunc(there, func(e os.DirEntry) bool {
		return len(e.Name()) == 10 && strings.HasPrefix(e.Name(), fmt.Sprint(movedIn))
	}), err
}

// wasOnce gives the was of a project that cannot be read, from its config.yaml with a mistake in it, or from what its records have
// of that. sure says that there is no more of it.
func (h *Home) wasOnce(name, folder string) (was []string, sure bool) {
	if real, err := h.lasting(folder); err == nil {
		folder = real
	}
	var d struct{ Was []string }
	b, err := os.ReadFile(declarationOf(folder))
	if sure = err == nil && yaml.Unmarshal(b, &d) == nil; len(d.Was) > 0 {
		return d.Was, sure
	}
	s := &Source{Name: name, Folder: folder, project: true, Loc: time.Local}
	h.enter(s)
	all, _, _ := s.load()
	all = slices.DeleteFunc(all, func(a *arrival) bool { return s.computer(a.Arrival) == movedIn }) // these have the text of another source
	_ = yaml.Unmarshal([]byte(lastDeclaration(all)), &d)
	return d.Was, sure || len(d.Was) > 0
}

// good takes failed/ out of SOURCE/failed/NAME: what a command printed that failed has its place beside the rest.
func good(old string) (name string, failed bool) {
	source, rest, _ := strings.Cut(old, "/")
	rest, failed = strings.CutPrefix(rest, failedFolder+"/")
	return source + "/" + rest, failed
}

// line gives the was line of a name, the longest there is, or "".
func (c *claim) line(old string) (was string) {
	for _, w := range c.was {
		if len(w) > len(was) && strings.HasPrefix(old, w+"/") {
			was = w
		}
	}
	return was
}

func (c *claim) read(all []*arrival) {
	c.files, c.folders = map[string]string{}, map[string]*evidence{}
	for _, a := range all {
		for _, m := range a.Set {
			if m.Was != "" && !a.void {
				c.files[m.Was] = m.Path
			}
		}
	}
	for old, now := range c.files {
		old, _ := good(old)
		now, was := strings.TrimPrefix(now, failedFolder+"/"), c.line(old)
		top := strings.Count(cmp.Or(was, "a/b"), "/") + 1 // what is above that is not spoken of
		parts, kept := strings.Split(old, "/"), true
		for i := len(parts) - 1; i >= top; i-- {
			folder := strings.Join(parts[:i], "/")
			e := c.folders[folder]
			if e == nil {
				e = &evidence{to: map[string]map[string]bool{}}
				c.folders[folder] = e
			}
			to, same := strings.CutSuffix("/"+now, "/"+strings.Join(parts[i:], "/"))
			if kept = kept && same; !kept {
				e.other = true
				continue
			}
			to = strings.TrimPrefix(to, "/")
			if e.to[to] == nil {
				e.to[to] = map[string]bool{}
			}
			e.to[to][parts[i]] = true
		}
	}
}

// where gives the places in the project where a folder may be, and whether that is sure. What was moved out of that very folder
// decides, then what was moved out of the one above it, and at last the was line, which leaves its own folder out. One thing by
// itself speaks for the others only when its folder kept its name: it may have been filed alone.
func (c *claim) where(folder, was string) (to []string, sure bool) {
	e := c.folders[folder]
	above := func() ([]string, bool) {
		if folder == was || !strings.Contains(folder, "/") {
			return []string{""}, e == nil || !e.other
		}
		up, sure := c.where(path.Dir(folder), was)
		for i := range up {
			up[i] = path.Join(up[i], path.Base(folder))
		}
		return up, sure
	}
	if e == nil || len(e.to) == 0 {
		return above()
	}
	to = slices.Sorted(maps.Keys(e.to))
	if len(to) > 1 {
		return to, false
	}
	if len(e.to[to[0]]) > 1 || path.Base(to[0]) == path.Base(folder) {
		return to, true
	}
	up, _ := above()
	for _, x := range up {
		if !slices.Contains(to, x) {
			to = append(to, x)
		}
	}
	return to, len(to) == 1
}

// spots gives where a file, or a folder with a / at its end, may be in this project.
func (c *claim) spots(old string) (out []spot, sure bool) {
	if now := c.files[old]; now != "" {
		return []spot{{project: c.project, name: now, from: c.line(old), exact: true}}, true
	}
	name, failed := good(old)
	was, isFolder := c.line(name), strings.HasSuffix(name, "/")
	folder, base := path.Dir(name), path.Base(name)
	if isFolder {
		folder, base = strings.TrimSuffix(name, "/"), ""
	}
	if c.unread || was == "" && !c.near(folder) {
		return nil, false
	}
	to, sure := c.where(folder, was)
	for _, t := range to {
		n := path.Join(t, base)
		if isFolder && n != "" {
			n += "/"
		}
		if failed {
			n = failedFolder + "/" + n
		}
		out = append(out, spot{project: c.project, name: n, from: was, left: was != "" && c.folders[was] != nil, part: was == ""})
	}
	return out, sure
}

// near says that something of this folder, or of one above it, is in the project, for when no was line says so.
func (c *claim) near(folder string) bool {
	for ; strings.Contains(folder, "/"); folder = path.Dir(folder) {
		if e := c.folders[folder]; e != nil {
			return len(e.to) > 0
		}
	}
	return false
}

// anywhere gives every place that any project gives for an old name.
func (f *Finder) anywhere(old string) (out []spot) {
	for _, c := range f.claims() {
		in, _ := c.spots(old)
		out = append(out, in...)
	}
	return out
}

// now says where an old name is: SOURCE/NAME, or SOURCE/FOLDER/. Several projects may have it. A record of that very file decides,
// then files that were moved out of that very folder, then the longer was line, then whether anything of that line came at all.
// To store, only a was line counts: without one the old source goes on.
func (f *Finder) now(old string, store bool) (p whereabouts) {
	type answer struct {
		c    *claim
		in   []spot
		sure bool
	}
	var all []answer
	for _, c := range f.claims() {
		in, sure := c.spots(old)
		if len(in) > 0 && !(store && in[0].from == "") && c.project != strings.SplitN(old, "/", 2)[0] {
			all = append(all, answer{c, in, sure})
		}
	}
	folder, _ := good(old)
	if folder = strings.TrimSuffix(folder, "/"); !strings.HasSuffix(old, "/") {
		folder = path.Dir(folder)
	}
	for _, better := range []func(a answer) int{
		func(a answer) int { return b2i(a.in[0].exact) },
		func(a answer) int { return b2i(!a.in[0].part) },
		func(a answer) int { return b2i(a.c.folders[folder] != nil && len(a.c.folders[folder].to) > 0) },
		func(a answer) int { return len(a.in[0].from) },
		func(a answer) int { return b2i(a.c.folders[a.in[0].from] != nil) },
	} {
		most := 0
		for _, a := range all {
			most = max(most, better(a))
		}
		all = slices.DeleteFunc(all, func(a answer) bool { return better(a) < most })
	}
	p.sure = len(all) == 1
	for _, a := range all {
		p.in, p.sure = append(p.in, a.in...), p.sure && a.sure && !a.in[0].part
	}
	return p
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// which asks where something goes that may go to several places, with a line to copy for each.
func (p whereabouts) which(old string, add bool) error {
	text := fmt.Sprintf("%s has moved, and nobody can say for sure where %s belongs now. Say it yourself, with one of these:", p.in[0].from, old)
	for _, w := range p.in {
		text += "\n  " + w.call(add) + " FILE"
	}
	return ErrUsage{text + "\n" + nothingStored}
}

func (w spot) call(add bool) string {
	to := ShellWord(w.project + ":" + cmp.Or(strings.TrimSuffix(w.name, "/"), "TASK"))
	if add {
		return "keep add " + to
	}
	return "keep put --under " + to
}

// movedAway refuses what would go where a folder of this source was before it moved into a project, however it is written. Where a
// project cannot be read, and nobody can say, that is no reason to lose what came in: it is stored, and Unsure says so.
func (h *Home) movedAway(s *Source, paths []string) error {
	h.Unsure = ""
	if s.project || s.Kind != Files || len(paths) == 0 {
		return nil
	}
	f, said := h.Finder(), map[string]bool{}
	for _, p := range paths {
		if strings.HasPrefix(p, "/") {
			continue
		}
		folder := strings.TrimPrefix(p, failedFolder+"/")
		if !strings.HasSuffix(folder, "/") {
			folder = strings.TrimPrefix(path.Dir(folder)+"/", "./")
		}
		old := f.asMoved(s.Name + "/" + folder)
		if at := f.now(old, true); at.certain() {
			return fmt.Errorf("%s has moved to the source %s: say %s", at.in[0].from, at.in[0].project, strings.TrimPrefix(at.in[0].call(h.Adds), "keep put "))
		} else if len(at.in) > 0 {
			return at.which(strings.TrimSuffix(old, "/"), h.Adds)
		}
		for _, c := range f.claims() {
			if w := c.line(old); c.unread && !said[c.project] && (w != "" || c.blind && folder != "") {
				said[c.project], h.Unsure = true, joined(h.Unsure, c.away(w, s.Name, folder))
			}
		}
	}
	return nil
}

// asMoved writes the old name of a folder as the was lines and the records do, when it differs only in capitals.
func (f *Finder) asMoved(old string) string {
	fold := func(p string) string { return strings.ToLower(cleanName(p)) }
	for _, c := range f.claims() {
		best := ""
		for _, w := range slices.Concat(c.was, slices.Sorted(maps.Keys(c.folders))) {
			if len(w) > len(best) && strings.Contains(w, "/") && strings.HasPrefix(fold(old), fold(w)+"/") && c.line(w+"/") != "" {
				best = w
			}
		}
		if best != "" {
			return best + "/" + strings.Join(strings.Split(old, "/")[strings.Count(best, "/")+1:], "/")
		}
	}
	return old
}

// renamed refuses a file that goes into a project by the name of its old folder, when that very file has another name there: it
// would be no version of it.
func (f *Finder) renamed(s *Source, folder string, paths []string) error {
	if folder == "" || !s.project {
		return nil
	}
	for _, p := range paths {
		if strings.HasSuffix(p, "/") || strings.HasPrefix(p, failedFolder+"/") {
			continue
		}
		at := f.now(folder+"/", true)
		if !at.certain() {
			return nil
		}
		rest, in := strings.CutPrefix(p, at.in[0].name)
		if !in {
			continue
		}
		for _, w := range f.now(folder+"/"+rest, true).in {
			if w.exact && w.name != p {
				say := spot{project: w.project, name: strings.TrimPrefix(path.Dir(w.name), ".")}.call(f.home.Adds)
				return ErrUsage{fmt.Sprintf("%s/%s is called %s in %s now. A new version of it: %s --name %s FILE. %s", folder, rest, w.name, w.project, say, ShellWord(path.Base(w.name)), nothingStored)}
			}
		}
	}
	return nil
}

// away says that the project cannot be read, and what may be there: asked is a name in source, or "".
func (c *claim) away(was, source, asked string) string {
	if was != "" {
		return c.notWhole(was, source)
	}
	folder, _, in := strings.Cut(asked, "/")
	if folder = source + "/" + folder; !in {
		folder = "folders of " + source
	}
	return fmt.Sprintf("the project %s cannot be read now, and %s may have moved there", c.project, folder)
}

func (c *claim) notWhole(was, source string) string {
	return fmt.Sprintf("the project %s, where %s has moved, could not be read whole, so something newer may be there", c.project, whatMoved(was, source))
}

// after gives what is current of a file in the project that its folder moved into, when that is not what the old source has.
// later says that it is the newer one of the two: the project had both, in that order, or it was read later. maybe says that nobody
// can tell whether it is the same file.
func (f *Finder) after(source, name string, old kept) (from spot, now Entry, later, maybe bool) {
	at := f.now(source+"/"+name, false)
	for _, w := range at.in {
		s, err := f.shelf(w.project)
		if err != nil {
			continue
		}
		x, ok := s.current()[w.name]
		if !ok || x.SHA256 == old.SHA256 {
			continue
		}
		had := s.has(Ref{Name: w.name, Sum: old.SHA256})
		if !had && w.part && !w.exact { // a file of that name beside others that were moved
			continue
		}
		e := Entry{Ref: reference(w.project, w.name, x.SHA256), Taken: x.by.read(x.Member).In(s.source.Loc)}
		if had { // these very bytes came along
			return w, e, s.since(w.name, old.SHA256), false
		}
		if from.project == "" {
			from, now, later, maybe = w, e, e.Taken.After(old.by.read(old.Member)), !w.exact && (w.left || !at.certain())
		}
	}
	return from, now, later, maybe
}

// since says that what is current of a file was read after these bytes last were. If not, they were passed over as doubtful.
func (s *shelf) since(name, sum string) bool {
	now, its, last, n := s.current()[name], 0, 0, 0
	for a, m := range membersInOrder(s.all) {
		if n++; m.Path != name {
			continue
		}
		if a == now.by {
			last = n
		}
		if strings.HasPrefix(m.SHA256, sum) {
			its = n
		}
	}
	return last > its
}

// movedNote says so to whoever asks by the old name, or gives "".
func (f *Finder) movedNote(source, name string, old kept) string {
	from, now, _, maybe := f.after(source, name, old)
	if from.project == "" {
		return ""
	}
	if maybe {
		return fmt.Sprintf("%s has moved, and nobody can say for sure where this file is now. It may be this one in the project %s, read %s: %s", whatMoved(from.from, source), from.project, now.Taken.Format(Printed), now.Ref)
	}
	return fmt.Sprintf("%s has moved to the project %s, which has another version, read %s: %s", whatMoved(from.from, source), from.project, now.Taken.Format(Printed), now.Ref)
}

// MovedOn gives the project that has a newer version of a cited file than the source it is cited from, or "".
func (f *Finder) MovedOn(r Ref) string {
	from, now, later, maybe := f.newer(r)
	if _, sum, _ := strings.Cut(now.Ref, " sha256:"); !later || maybe || strings.HasPrefix(r.Sum, sum) {
		return ""
	}
	return from.project
}

func (f *Finder) newer(r Ref) (from spot, now Entry, later, maybe bool) {
	s, err := f.shelf(r.Source)
	if err != nil || s.source.Kind != Files {
		return
	}
	if old, ok := s.current()[r.Name]; ok {
		return f.after(r.Source, r.Name, old)
	}
	return
}

// Unsure says that a newer version of what is cited by an old name may be in a project that cannot be read, or not whole, or that
// has a file which may be it, or gives "".
func (f *Finder) Unsure(r Ref) (project, note string) {
	if s, err := f.shelf(r.Source); err == nil && (s.source.project || s.source.Kind != Files) {
		return "", ""
	}
	old, blind := r.Source+"/"+r.Name, (*claim)(nil)
	name, _ := good(old)
	for _, c := range f.claims() {
		if c.project == r.Source {
			continue
		}
		w := c.line(name)
		if s, err := f.shelf(c.project); (w != "" || c.files[old] != "") && (err != nil || !s.whole) {
			return c.project, c.notWhole(w, r.Source)
		}
		if c.blind && blind == nil && strings.Contains(r.Name, "/") {
			blind = c
		}
	}
	if from, _, _, maybe := f.newer(r); maybe {
		return from.project, fmt.Sprintf("%s has moved, and nobody can say for sure where this is now; the project %s has another version of what may be it", whatMoved(from.from, r.Source), from.project)
	}
	if blind != nil {
		return blind.project, blind.away("", r.Source, "") // one line for all of a text
	}
	return "", ""
}

// has says that a project has something of that name now: a file, or a folder with a / at its end.
func (f *Finder) has(w spot) bool {
	s, err := f.shelf(w.project)
	if err != nil {
		return false
	}
	if _, ok := s.current()[w.name]; ok || w.name != "" && !strings.HasSuffix(w.name, "/") {
		return ok
	}
	for p := range s.current() {
		if covered(w.name, p) {
			return true
		}
	}
	return false
}

// MovedTo finds what somebody asks for as SOURCE/NAME in the project it moved into, for when that source is not there any more.
func (f *Finder) MovedTo(old string) (project, name string) {
	if at := f.now(old, false); len(at.in) == 1 && (at.certain() || at.in[0].exact) && f.has(at.in[0]) {
		return at.in[0].project, at.in[0].name
	}
	return "", ""
}

// there says where a file is that the old source never had, or gives "".
func (f *Finder) there(source, asked string) string {
	if project, name := f.MovedTo(source + "/" + asked); project != "" {
		return "It is in the project " + project + ": " + askFor(project, name)
	}
	var out []string
	for _, w := range f.now(source+"/"+asked, false).in {
		if f.has(w) {
			out = append(out, "It may be in the project "+w.project+": "+askFor(w.project, w.name))
		}
	}
	return strings.Join(out, ". ")
}

func askFor(project, name string) string {
	if name == "" {
		return "keep latest " + project
	}
	return "keep latest " + project + " " + ShellWord(name)
}

// Went says where the folders of a source moved to, for whoever asks for the source, or for such a folder, as a whole.
func (f *Finder) Went(name, verb string) (out []string) {
	for _, c := range f.claims() {
		for _, w := range c.was {
			if c.project != name && strings.HasPrefix(w+"/", name+"/") {
				out = append(out, fmt.Sprintf("%s has moved to the project %s: keep %s %s", w, c.project, verb, c.project))
			}
		}
	}
	return out
}

func (s *shelf) current() map[string]kept {
	if s.now == nil {
		s.now = s.source.current(s.all)
	}
	return s.now
}

// covered says that a file is what was asked for: by its name, by a folder with a / at its end, or as one of all.
func covered(asked, name string) bool {
	return name == asked || (asked == "" || strings.HasSuffix(asked, "/")) && strings.HasPrefix(name, asked)
}

// beside says what an answer by the old name leaves out: files that only the project has, and that a project could not be read.
// now is what the old source has.
func (f *Finder) beside(source, asked string, now map[string]kept) (note string) {
	folders := strings.Contains(asked, "/")
	for p := range now {
		folders = folders || covered(asked, p) && strings.Contains(p, "/")
	}
	all := covered(asked, asked+"x") // of a single file the answer is an error, which says it
	for _, c := range f.claims() {
		if c.project == source {
			continue
		}
		var from, in []string // what of the source is asked for, and where that is in the project
		for _, w := range c.was {
			folder := strings.TrimPrefix(w, source+"/") + "/"
			if !strings.HasPrefix(w, source+"/") || !covered(asked, folder) && !strings.HasPrefix(asked, folder) {
				continue
			}
			from = append(from, w)
			if strings.HasPrefix(asked, folder) {
				folder = asked
			}
			if to, _ := c.where(source+"/"+strings.TrimSuffix(folder, "/"), w); all && c.line(source+"/"+folder+"x") == w {
				in = append(in, to...)
			}
		}
		for _, w := range from {
			if s, err := f.shelf(c.project); err != nil || !s.whole {
				note = joined(note, c.notWhole(w, source))
			}
		}
		if len(from) == 0 && c.blind && folders {
			note = joined(note, c.away("", source, asked))
		}
		s, err := f.shelf(c.project)
		if err != nil || !all || c.unread {
			continue
		}
		mine, beside := map[string]bool{}, map[string]bool{}
		for old, to := range c.files {
			if rest, ok := strings.CutPrefix(old, source+"/"); ok && covered(asked, rest) {
				mine[to] = true
				if len(from) == 0 { // no was line: only what stands beside the files that were moved
					beside[path.Dir(to)] = true
				}
			}
		}
		if len(from) > 0 {
			for p := range now {
				places, _ := c.spots(source + "/" + p)
				for _, w := range places {
					mine[w.name] = true
				}
			}
		} else if len(beside) > 0 {
			from = []string{whatMoved("", source)}
		}
		only, dirs := 0, map[string]bool{}
		for p := range s.current() {
			if mine[p] || strings.HasPrefix(p, failedFolder+"/") || !beside[path.Dir(p)] && !slices.ContainsFunc(in, func(to string) bool { return to == "" || strings.HasPrefix(p, to+"/") }) {
				continue
			}
			only++
			dirs[path.Dir(p)] = true
		}
		if only == 0 {
			continue
		}
		slices.Sort(in)
		if in = slices.Compact(in); len(in) == 0 {
			in = slices.Collect(maps.Keys(dirs))
		}
		ask := ""
		if len(in) == 1 && in[0] != "" && in[0] != "." {
			ask = in[0] + "/"
		}
		has := " has"
		if len(from) > 1 {
			has = " have"
		}
		note = joined(note, fmt.Sprintf("only in the project %s, where %s moved: %d files: %s", c.project, strings.Join(from, ", ")+has, only, askFor(c.project, ask)))
	}
	return note
}

func sentence(text string) string { return strings.ToUpper(text[:1]) + text[1:] }
