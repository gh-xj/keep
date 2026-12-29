package store

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type PutOptions struct {
	Paths   []string
	Covers  string
	Taken   *string // nil is now; an empty one is a mistake, usually an unset variable
	Failed  []string
	Partial bool
	Nothing bool
	Name    string // files: what In is called; Paths then has a -
	In      io.Reader
	Under   string   // files: the folder they go into
	Notes   []string // key=value
	List    []byte   // more paths, each with its own address or notes; nil when there is none
	By      string
	Saw     []byte   // the names of all that is there, one a line; nil when nobody says
	Of      []string // the parts Saw lists, when that is not the whole source

	DryRun bool // say what would happen and store nothing

	run *captured // keep run: what a command printed, in place of Paths
}

// ErrUsage is a call that cannot be understood; nothing was looked at.
type ErrUsage struct{ Text string }

func (e ErrUsage) Error() string { return e.Text }

type input struct {
	from string // where it is now
	path string // what it is called inside the arrival

	aside bool              // it is what a run printed and keep refused; its folder is to be deleted
	ran   *Run              // the command that printed it, then
	piped bool              // it came from standard input, and from is a file of our own
	notes map[string]string // what --list says of it
}

func (i input) String() string {
	if i.piped {
		return "standard input"
	}
	return i.from
}

const nothingStored = "Nothing was stored."

// lastly is an error with what can be done about it. That is for the end of an answer: a command is copied up to there.
type lastly struct {
	error
	do string
}

func (e lastly) Error() string { return e.error.Error() + ". " + e.do }
func (e lastly) Unwrap() error { return e.error }

// refusal says with an error that nothing was stored, or run: before what can be done about it.
func refusal(err error, nothing string) error {
	if e := (lastly{}); errors.As(err, &e) {
		return fmt.Errorf("%w. %s %s", e.error, nothing, e.do)
	}
	return fmt.Errorf("%w. %s", err, nothing)
}

func modified(file string) time.Time {
	if i, err := os.Stat(file); err == nil {
		return i.ModTime()
	}
	return time.Time{}
}

// gather lists the files behind the arguments. A folder handed to a rows source stands for its
// contents; a files source keeps the folder's own name, so two folders cannot run into each other.
func (s *Source) gather(paths []string, named bool) (out []input, folders, twice []string, err error) {
	seen := map[string]int{} // name -> its place in out
	add := func(from, name string) error {
		name = slash(name)
		if s.Kind == Rows && !named && !strings.HasSuffix(name, rowsExt) {
			return fmt.Errorf("%s: a rows source takes <object>.jsonl files only. %s", from, nothingStored)
		}
		if n, ok := seen[name]; ok {
			if !sameBytes(out[n].from, from) {
				return fmt.Errorf("%s: two files would be called %s. %s", from, name, nothingStored)
			}
			ran, _ := ranThere(from, nil)
			had, _ := ranThere(out[n].from, nil)
			a, b := modified(out[n].from), modified(from)
			if ran != nil || had == nil && b.After(a) { // the one of which it is known that a command printed it, or the newest
				out[n].from, a, b = from, b, a
			}
			left := name
			if !a.Equal(b) {
				left += fmt.Sprintf(" (with the time %s; left out: %s)", a.In(s.Loc).Format(Printed), b.In(s.Loc).Format(Printed))
			}
			twice = append(twice, left)
			return nil
		}
		seen[name] = len(out)
		out = append(out, input{from: from, path: name})
		return nil
	}
	own, err := filepath.EvalSymlinks(s.Folder)
	if err != nil {
		return nil, nil, nil, err
	}
	for _, p := range paths {
		abs, err := filepath.Abs(p)
		if err != nil {
			return nil, nil, nil, err
		}
		real, err := filepath.EvalSymlinks(abs)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("%s: %w. %s", p, errors.Unwrap(err), nothingStored)
		}
		if real == own || strings.HasPrefix(real, own+"/") || strings.HasPrefix(own, real+"/") {
			return nil, nil, nil, fmt.Errorf("%s: that is where keep stores this source. %s", p, nothingStored)
		}
		info, err := os.Stat(real)
		if err != nil {
			return nil, nil, nil, err
		}
		if filepath.Base(abs) == ".DS_Store" {
			continue
		}
		if info.Mode().IsRegular() {
			if err := add(real, filepath.Base(abs)); err != nil {
				return nil, nil, nil, err
			}
			continue
		}
		if s.Kind == Files {
			if f := slash(filepath.Base(abs)); !slices.Contains(folders, f) {
				folders = append(folders, f)
			}
		}
		err = filepath.WalkDir(real, func(f string, d fs.DirEntry, err error) error {
			if err != nil {
				return fmt.Errorf("%w. %s", err, nothingStored)
			}
			if d.IsDir() || d.Name() == ".DS_Store" {
				return nil
			}
			if !d.Type().IsRegular() {
				return fmt.Errorf("%s: it is a link or a device, not a file. %s", f, nothingStored)
			}
			rel, err := filepath.Rel(real, f)
			if err != nil {
				return err
			}
			if s.Kind == Files {
				rel = filepath.Join(filepath.Base(abs), rel)
			}
			return add(f, rel)
		})
		if err != nil {
			return nil, nil, nil, err
		}
	}
	return out, folders, twice, nil
}

// sameBytes says that two files have the same bytes; one that cannot be read is not the same as anything.
func sameBytes(a, b string) bool {
	x, err := hashFile(a)
	y, err2 := hashFile(b)
	return err == nil && err2 == nil && x == y
}

// Copied is called when a file was read to its end, before it is looked at again; a test can change it there.
var Copied = func(from string) {}

// copyWhole copies a file that may be in use and gives its hash. A file that keeps changing is refused.
func copyWhole(from, to string) (sum string, info fs.FileInfo, err error) {
	for try := 0; try < 5; try++ {
		if try > 0 {
			time.Sleep(200 * time.Millisecond)
			if err := os.Remove(to); err != nil {
				return "", nil, err
			}
		}
		in, err := os.Open(from)
		if err != nil {
			return "", nil, err
		}
		before, err := in.Stat()
		if err != nil {
			in.Close()
			return "", nil, err
		}
		out, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			in.Close()
			return "", nil, err
		}
		h := sha256.New()
		n, err := io.Copy(io.MultiWriter(out, h), in)
		in.Close()
		if err = errors.Join(err, out.Sync(), out.Close()); err != nil {
			return "", nil, err
		}
		Copied(from)
		after, err := os.Stat(from)
		if err != nil {
			return "", nil, err
		}
		if n == before.Size() && after.Size() == before.Size() && after.ModTime().Equal(before.ModTime()) {
			return hex.EncodeToString(h.Sum(nil)), before, errors.Join(os.Chtimes(to, before.ModTime(), before.ModTime()), os.Chmod(to, 0o400))
		}
	}
	return "", nil, errors.New("it is still being written; stop the writer or hand over a copy")
}

// movedAside is a refusal of a put that had found what a killed one left in the folder for large files. That was moved before anything
// else could refuse, so "Nothing was stored" is not all there is to say.
type movedAside struct {
	error
	text string
}

func (e movedAside) Error() string { return e.text }
func (e movedAside) Unwrap() error { return e.error }

// Others says when what was moved aside is not to be deleted. Whose the files are is told by their bytes, and a second project of
// the same name can have stored the same ones there: a keep before 0.13.0 leaves the list of a killed put where it is.
func (r *Record) Others() string {
	return fmt.Sprintf("If another project called %s stores into %s too, see first that keep check is fine there", r.Source, filepath.Dir(r.Aside))
}

// aside adds to a refusal where what a killed put left was moved to.
func (r *Record) aside(err error) error {
	if err == nil || r.Aside == "" {
		return err
	}
	said := fmt.Sprintf("What a put that was killed had left under arrival %d is in %s now, and no arrival of this project speaks of it: keep it or delete it. %s", r.Arrival, r.Aside, r.Others())
	text := err.Error()
	if !strings.Contains(text, nothingStored) {
		return movedAside{err, strings.TrimSuffix(text, ".") + ". " + said}
	}
	return movedAside{err, strings.Replace(text, nothingStored, said+". "+nothingStored, 1)}
}

// Put stores one arrival, whole or not at all.
func (h *Home) Put(name string, o PutOptions) (stored *Record, err error) {
	s, err := h.Open(name)
	if err != nil {
		return nil, err
	}
	if s.Closed != "" {
		return nil, fmt.Errorf("nothing may be stored in %s (closed in %s): %s. %s", s.Name, s.yaml(), s.Closed, nothingStored)
	}
	listed, own, err := s.readFileList(o.List)
	if err != nil {
		return nil, err
	}
	o.Paths = append(slices.Clone(o.Paths), listed...)
	if o.Nothing && len(o.Paths) > 0 {
		return nil, ErrUsage{"--nothing says there was nothing to hand over, but files were given"}
	}
	if s.Kind == Files && !o.Nothing && o.Covers == "" && (s.Every != "none" || s.Due != "") && len(o.Paths) > 0 {
		return nil, ErrUsage{"which period does this cover? Add --covers 2026-03 or --covers 2026-03-05..2026-03-31, or --covers none if it has no period. Missing months are found by it"}
	}
	if o.Covers == "none" {
		o.Covers = ""
	}
	if o.Covers != "" {
		if s.Kind == Rows {
			return nil, ErrUsage{"--covers is for files; a rows source takes the time from each row"}
		}
		if _, _, err := ParsePeriod(o.Covers, s.Loc); err != nil {
			return nil, ErrUsage{"--covers: " + err.Error()}
		}
	}
	notes, err := readNotes(o.Notes)
	if err != nil {
		return nil, err
	}
	if o.Under != "" {
		if s.Kind == Rows {
			return nil, ErrUsage{"--under is for files; a rows source takes the name of the object from the name of the file"}
		}
		if o.Under, err = underFolder(o.Under); err != nil {
			return nil, err
		}
	}
	now := h.Now()
	taken := now
	for _, f := range o.Failed {
		if f == "" {
			return nil, ErrUsage{"--failed needs the name of the part"}
		}
	}
	ownTime := o.Taken != nil && *o.Taken == byFile // worked out when the files are known
	if o.Taken != nil && !ownTime {
		from, to, err := parseUnit(*o.Taken, s.Loc)
		if err != nil {
			return nil, ErrUsage{"--taken: " + err.Error()}
		}
		if from.After(now) {
			return nil, ErrUsage{"--taken is in the future"}
		}
		if taken = from; to.After(from) { // some time that day: after everything else of that day
			taken = to.Add(-time.Second)
		}
		if taken.After(now) {
			taken = now
		}
	}
	said := o.Nothing
	counts := said && o.Covers != "" && s.Quiet != "" && !o.Partial && len(o.Failed) == 0
	looks, err := o.looks()
	if err != nil {
		return nil, err
	}
	piped, done, err := s.piped(&o, now)
	defer func() { done() }()
	if err != nil {
		return nil, err
	}
	in, folders, twice, err := s.gather(slices.DeleteFunc(slices.Clone(o.Paths), func(p string) bool { return p == "-" }), o.Name != "")
	if err != nil {
		return nil, err
	}
	for _, p := range piped {
		if n := slices.IndexFunc(in, func(i input) bool { return i.path == p.path }); n >= 0 {
			if !sameBytes(in[n].from, p.from) {
				return nil, fmt.Errorf("%s: two files would be called %s. %s", p, p.path, nothingStored)
			}
			twice = append(twice, p.path)
			continue
		}
		in = append(in, p)
	}
	if o.Name != "" && len(piped) == 0 && o.run == nil {
		if len(in) != 1 || len(folders) > 0 || len(listed) > 0 {
			return nil, ErrUsage{"--name is what one file is to be called: one PATH that is a file, or - for standard input. " + nothingStored}
		}
		if in[0].path, err = s.callIt(o.Name); err != nil {
			return nil, err
		}
	}
	var days []time.Time
	var ahead time.Time
	if ownTime {
		for _, i := range in {
			if i.piped {
				return nil, ErrUsage{"--taken file is the time of the files handed over, and standard input has none. " + nothingStored}
			}
			if f, err := os.Stat(i.from); err == nil {
				if days = append(days, f.ModTime()); f.ModTime().After(now) {
					ahead, days[len(days)-1] = f.ModTime().In(s.Loc), now
				}
			}
		}
		if len(days) == 0 {
			return nil, ErrUsage{"--taken file is the time of the files handed over, and there is none. " + nothingStored}
		}
		from, to := slices.MinFunc(days, time.Time.Compare), slices.MaxFunc(days, time.Time.Compare)
		if a, b := from.In(s.Loc).Format(time.DateOnly), to.In(s.Loc).Format(time.DateOnly); a != b && (s.Kind == Rows || o.Covers != "") {
			return nil, ErrUsage{fmt.Sprintf("--taken file: these files are from %s to %s, and here one time stands for all that is handed over at once. Hand over those of each day by themselves. %s", a, b, nothingStored)}
		}
		days = []time.Time{from.In(s.Loc), to.In(s.Loc)}
		if to.Before(now) { // the newest of them: by then all were there
			taken = to
		}
	}
	if from, _, _ := ParsePeriod(o.Covers, s.Loc); o.Covers != "" && from.After(taken) {
		return nil, ErrUsage{"--covers: that period had not started when this was read"}
	}
	for i := range in {
		in[i].notes = own[in[i].path]
		if ran, run := ranThere(in[i].from, notes); ran != nil {
			in[i].ran = run
			in[i].aside = true
			maps.Copy(ran, in[i].notes)
			in[i].notes = ran
		}
	}
	if o.Under != "" {
		if o.run != nil && o.run.script != nil {
			o.run.Script.Path = path.Join(o.Under, o.run.Script.Path)
		}
		for i := range in {
			in[i].path = path.Join(o.Under, in[i].path)
		}
		for i := range folders {
			folders[i] = path.Join(o.Under, folders[i])
		}
	}
	for _, i := range in {
		if s.Kind == Files && !citable(s.Name, i.path) {
			return nil, uncitable(i.path)
		}
		if i.ran.Failed() && !strings.HasPrefix(i.path, failedFolder+"/") {
			return nil, fmt.Errorf("%s: the command that printed this failed (%s), and as %q it would be taken for an answer. Hand it over with --under %s. %s", i, i.ran.How(), i.path, asWritten(path.Join(failedFolder, o.Under)), nothingStored)
		}
	}
	goes := slices.Clone(folders)
	for i := range goes {
		goes[i] += "/"
	}
	for _, i := range in {
		goes = append(goes, i.path)
	}
	if err := h.mayGo(s, goes); err != nil {
		return nil, err
	}
	if len(o.Paths) == 0 && len(o.Failed) > 0 {
		o.Nothing = true // the whole message is that a part could not be read
	}
	if len(in) == 0 && !o.Nothing {
		return nil, ErrUsage{"no file was found to store. If you looked and there was nothing new, say so with --nothing"}
	}

	if !o.DryRun {
		var stop <-chan os.Signal
		if o.run != nil {
			stop = o.run.stop
		}
		unlock, err := lockUnless(stop, filepath.Join(s.Folder, ".lock"))
		if err != nil {
			return nil, err
		}
		defer unlock()
	}
	if err := h.becomes(s, o.DryRun); err != nil {
		return nil, fmt.Errorf("%w. %s", err, nothingStored)
	}
	all, _, err := s.load()
	if err != nil {
		return nil, ErrUnreached{err}
	}
	if err := s.understood(all); err != nil {
		return nil, err
	}
	if looks != nil && o.Taken != nil {
		if err := listedSince(all, taken, s.Loc); err != nil {
			return nil, err
		}
	}
	r := &Record{Nothing: said, Counts: counts, Source: s.Name, Put: now.UTC(), Taken: taken.UTC(), Covers: o.Covers,
		Failed: o.Failed, Partial: o.Partial, Folders: folders, Declared: s.declared(), Looks: looks,
		Format: 1, Yaml: s.yaml(), By: o.By, Program: h.Program, Notes: notes, Run: o.run.record(), dry: o.DryRun}
	if ownTime {
		r.TakenFrom, r.Days, r.Ahead = byFile, days, ahead
	}
	if o.run != nil {
		r.script = o.run.script
	}
	if s.project {
		r.Format = 2
	}
	r.Machine, _ = os.Hostname()
	if b, err := os.ReadFile(s.yaml()); err == nil && string(b) != lastDeclaration(all) {
		r.Declaration = string(b)
	}
	if r.Arrival, r.Previous, err = s.next(all); err != nil {
		return nil, err
	}
	r.After = s.haveSeen(all)
	if r.backfill() {
		r.doubt("old-parts", len(r.Failed))
	}
	incoming := s.stage // only ever holds an arrival that was never finished
	stage := s.staged(r.Arrival)
	if o.DryRun {
		if incoming, err = os.MkdirTemp("", "keep-"); err != nil { // nothing in the source is touched
			return nil, err
		}
		stage = filepath.Join(incoming, number(r.Arrival))
	} else {
		if s.interrupted {
			if err := s.setLast(s.lastNumber, s.lastSum); err != nil {
				return nil, fmt.Errorf("%w. %s", err, nothingStored)
			}
		}
		if err := os.RemoveAll(incoming); err != nil {
			return nil, err
		}
	}
	leave := false
	defer func() {
		if !leave {
			_ = os.RemoveAll(incoming)
		}
	}()
	defer s.clearOut(r)
	defer func() {
		if stored == nil {
			err = r.aside(err)
		}
	}()
	if err := os.MkdirAll(filepath.Join(stage, "files"), 0o700); err != nil {
		return nil, err
	}
	sums := map[string]string{}
	if s.Kind == Rows {
		err = s.stageRows(r, all, in, stage, sums)
	} else {
		err = h.stageFiles(s, r, all, in, stage, sums)
	}
	if err == nil && looks != nil {
		err = s.stageSaw(r, all, o.Saw, stage, sums)
	}
	if err != nil {
		return nil, fmt.Errorf("%w. %s", err, nothingStored)
	}
	empty := r.Handed == 0 // rows
	for _, m := range r.Set {
		if empty = m.Bytes == 0; !empty {
			break
		}
	}
	if empty && !o.Nothing && o.run == nil { // a command that printed nothing said so; this is what a collector that broke hands over
		return nil, ErrUsage{"what you handed over is empty, so it does not count as a look. If you looked and there was nothing, say so with --nothing. " + nothingStored}
	}
	if s.project {
		if err := h.staysOut(r, in); err != nil {
			return nil, err
		}
	}
	r.unsaid(s)
	slices.Sort(twice)
	for _, name := range slices.Compact(twice) {
		r.Twice = append(r.Twice, path.Join(o.Under, name))
	}
	s.fill(r, all)
	target := filepath.Join(s.arrivalsDir(), number(r.Arrival))
	paths := []string{filepath.Join(target, "record.json")}
	if !s.project { // there the hashes are meant to be in git
		paths = append(paths, filepath.Join(target, "SHA256SUMS"))
	}
	for p := range sums {
		paths = append(paths, filepath.Join(target, filepath.FromSlash(p)))
	}
	if !o.DryRun {
		if err := h.ignore(s); err != nil {
			return nil, fmt.Errorf("%w. %s", err, nothingStored)
		}
	}
	if n, err := s.inPlainGit(paths); err != nil {
		return nil, refusal(err, nothingStored)
	} else if n > 0 {
		return nil, fmt.Errorf("git would hold %d files in plain text. %s %s", n, nothingStored, s.outOfGit())
	}

	r.NoGit = s.noGit

	var far []string // large files are in another folder, which can be in a repository of its own
	for _, m := range r.Set {
		if m.Outside && s.Outside() != "" {
			far = append(far, filepath.Join(s.Outside(), "arrivals", filepath.FromSlash(m.At)))
		}
	}
	if n, err := inPlainGit(s.Outside(), far); err != nil {
		return nil, fmt.Errorf("%w. %s", err, nothingStored)
	} else if n > 0 {
		return nil, fmt.Errorf("git would hold %d large files in plain text. %s. %s", n, s.largeOutOfGit(), nothingStored)
	}

	if o.DryRun {
		return r, nil
	}
	if s.project { // not before all that can refuse
		if r.OffList, err = h.Enlist(s); err != nil {
			return nil, fmt.Errorf("%w. %s", err, nothingStored)
		}
	}
	list := formatSums(sums)
	r.Sums = hash(list)
	b, err := json.MarshalIndent(r, "", " ")
	if err != nil {
		return nil, err
	}
	err = errors.Join(writeNew(filepath.Join(stage, "SHA256SUMS"), list, 0o400), writeNew(filepath.Join(stage, "record.json"), append(b[:len(b):len(b)], '\n'), 0o400))
	if err != nil {
		return nil, fmt.Errorf("%w. %s", err, nothingStored)
	}
	err = filepath.WalkDir(stage, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			err = syncDir(p)
		}
		return err
	})
	if err == nil {
		err = os.MkdirAll(s.arrivalsDir(), 0o700)
	}
	if err == nil {
		err = s.moveOut(r, all)
	}
	if err == nil {
		err = s.setLast(r.Arrival, hash(append(b, '\n')))
	}
	if err == nil {
		if err = os.Rename(stage, target); err != nil {
			leave = s.setLast(r.Arrival-1, r.Previous) != nil // then .incoming/ shows that nothing was lost
		}
	}
	if err != nil {
		return nil, fmt.Errorf("%w. %s", err, nothingStored)
	}
	r.moved = "" // for good
	if s.project {
		r.ToCommit = s.toCommit(r.Arrival)
	}
	return r, syncDir(s.arrivalsDir())
}

func syncDir(p string) error {
	f, err := os.Open(p)
	if err != nil {
		return err
	}
	return errors.Join(f.Sync(), f.Close())
}

// lastDeclaration gives source.yaml as an arrival last wrote it down.
func lastDeclaration(all []*arrival) (text string) {
	for _, a := range all {
		if a.Declaration != "" {
			text = a.Declaration
		}
	}
	return text
}

func (s *Source) declared() Declared {
	return Declared{Kind: s.Kind, Every: s.Every, Due: s.Due, Quiet: s.Quiet, From: s.From, Zone: s.Zone, ID: s.ID, Time: s.Time}
}

// ahead gives an arrival number that source.yaml speaks of and that is higher than any there has been, or that no arrival can
// have: in a project every computer counts from 1 behind its own number, so NNNN000000 is none.
func (s *Source) ahead(all []*arrival) int {
	tops := s.tops(all)
	none := func(n int) bool { return n > tops[s.computer(n)] || s.project && n > 0 && n%perComputer == 0 }
	for _, v := range s.Void {
		if n := int(v.Arrival); none(n) {
			return n
		}
	}
	for _, e := range s.Explained {
		if n := int(e.Arrival); none(n) {
			return n
		}
	}
	return 0
}

// largeOutOfGit says what to do when git would hold the large files.
func (s *Source) largeOutOfGit() string {
	return s.Outside() + " is in a git repository: ignore it there, or name a folder outside of one for the large files"
}

// outOfGit says what to do when git would hold what is kept in plain text.
func (s *Source) outOfGit() string {
	rules, holds := "", false
	if s.project {
		rules, holds, _ = s.keepsOut()
	}
	if holds {
		if line := s.takeOut(); line != "" {
			return "git has originals of it already, and .gitignore does not take those out. This does, and leaves the files on this disk; commit after it. If they were committed before, they stay in the history, and git deletes them wherever it goes from such a commit to the new one, as with git pull on another computer: copy them first. " + line
		}
		if p := s.stray(); p != "" {
			return p + " lets them into git, and keep did not put it there: delete it"
		}
	}
	if s.project {
		file, again := filepath.Join(s.Folder, ".gitignore"), "cd "+ShellWord(filepath.Dir(s.Folder))+" && keep declare --here"
		if _, err := os.Lstat(file); notThere(err) {
			return fmt.Sprintf("%s is gone; this writes it again: %s", file, again)
		}
		if holds && rules != gitRules { // as one that names a single arrival
			return "a line that was added to " + file + " by hand lets them into git: take it out"
		}
		return fmt.Sprintf("%s was changed. This writes it again as keep has it, and what was added to it by hand is gone then, so copy that first: %s", file, again)
	}
	return fmt.Sprintf("Add %s to the encryption rules in .gitattributes, or put the source outside the repository", s.Folder)
}

func (s *Source) stageRows(r *Record, all []*arrival, in []input, stage string, sums map[string]string) error {
	broken, future := 0, 0
	store := func(p string, b []byte) error {
		if len(b) == 0 {
			return nil
		}
		to := filepath.Join(stage, filepath.FromSlash(p))
		sums[p] = hash(b)
		return errors.Join(os.MkdirAll(filepath.Dir(to), 0o700), writeNew(to, b, 0o400))
	}
	for which, i := range in { // its name may be somebody's, so it is not said
		b, err := os.ReadFile(i.from)
		if err != nil {
			return err
		}
		object := strings.TrimSuffix(i.path, rowsExt)
		handed := lines(b, s.Loc, r.Declared)
		r.Handed += len(handed)
		past, bytesOf, _, err := s.history(all, object, false) // a damaged file must not keep a good copy out
		if err != nil {
			return err
		}
		add, again, order, versions, twice := sift(past, bytesOf, handed)
		for n, l := range handed {
			r.Refs = append(r.Refs, reference(s.Name, object+"#"+l.name(r.Declared.ID), order[n]))
		}
		r.Versions += versions
		r.doubt("id-twice", twice)
		var out []byte
		for _, a := range add { // rows kept before stay, whatever they are called
			if !citable(s.Name, object+"#"+a.name(r.Declared.ID)) { // the name may be somebody's, so it is not said
				return ErrUsage{fmt.Sprintf("file %d of %d, line %d: the line keep would print to cite this row cannot be read back: its id or the name of its object holds something such as \" sha256:\" or a line break. Change that; --name calls the object something else", which+1, len(in), a.n)}
			}
			if !a.whole {
				if broken++; broken == 1 {
					r.Unread = fmt.Sprintf("file %d of %d, line %d: %s", which+1, len(in), a.n, a.lacks(r.Declared, s.Loc))
				}
			} else if a.at.After(r.latestItem()) {
				future++
			}
			out = append(append(out, a.line...), '\n')
		}
		r.Kept += len(add)
		seen := strings.Join(again, "\n")
		if seen != "" {
			seen += "\n"
		}
		if err := errors.Join(store(rowsPath(object), out), store(seenPath(object), []byte(seen))); err != nil {
			return fmt.Errorf("%s: %w", i.from, err)
		}
	}
	r.doubt("unreadable-rows", broken)
	r.doubt("future-rows", future)
	return nil
}

// latestItem is the last moment an item of this arrival can honestly carry. Anything later is a
// broken clock or a misread field, and must not make the source look alive.
func (r *Record) latestItem() time.Time { return r.Taken.Add(24 * time.Hour) }

func (r *Record) doubt(code string, n int) {
	if n == 0 {
		return
	}
	for i := range r.Doubts {
		if r.Doubts[i].Code == code {
			r.Doubts[i].Count += n
			return
		}
	}
	r.Doubts = append(r.Doubts, Doubt{Code: code, Count: n})
}

func (h *Home) stageFiles(s *Source, r *Record, all []*arrival, in []input, stage string, sums map[string]string) error {
	where := map[string]string{} // hash -> bytes already kept, relative to arrivals/
	checked := map[string]bool{}
	names := namesOf(all)
	for _, a := range all {
		if c := s.computer(a.Arrival); c != s.own && c != movedIn { // another computer has the say over what is there
			continue
		}
		for p, sum := range a.sums {
			if where[sum] == "" {
				where[sum] = number(a.Arrival) + "/" + p
			}
		}
	}
	keep := func(i input) (Member, bool, error) { // one file; false when the bytes were there already
		p := path.Join("files", i.path)
		to := filepath.Join(stage, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
			return Member{}, false, err
		}
		outside, err := s.tooLarge(i.from, r, all, h.Moved)
		if err != nil {
			return Member{}, false, err
		}
		if outside != "" {
			to = filepath.Join(outside, filepath.FromSlash(p))
			if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
				return Member{}, false, err
			}
		}
		sum, info, err := copyWhole(i.from, to)
		if err != nil {
			return Member{}, false, fmt.Errorf("%s: %w", i.from, err)
		}
		if at := where[sum]; at != "" && !checked[at] { // point only at bytes that are still good
			if now, err := hashFile(s.kept(at)); err != nil || now != sum {
				if !r.dry && s.away(at) == "" {
					_ = h.found(s, at, info.Size())
				} // the good bytes are stored now; check says it when nothing can be written there
				where[sum] = ""
			}
			checked[at] = true
		}
		m := Member{Path: i.path, Modified: info.ModTime().UTC(), At: where[sum], SHA256: sum, Bytes: info.Size(), Notes: i.notes}
		if m.At != "" {
			m.Outside = s.outside[m.At]
			return m, false, os.Remove(to)
		}
		m.At = number(r.Arrival) + "/" + p
		if outside != "" {
			if r.large, m.Outside = true, true; r.built == nil {
				r.built = map[string]string{}
			}
			r.built[p] = sum
			if err := os.Symlink(filepath.Join(s.Large.At, "arrivals", filepath.FromSlash(m.At)), filepath.Join(stage, filepath.FromSlash(p))); err != nil {
				return Member{}, false, err
			}
		}
		where[sum] = m.At
		sums[p] = sum
		return m, true, nil
	}
	failed := s.onlyFailed(all)
	for _, i := range in {
		m, fresh, err := keep(i)
		if err != nil {
			return err
		}
		if fresh {
			r.Kept++
		}
		sum := m.SHA256
		if was := firstWith(all, m.Path, sum); was != nil && r.Run == nil && !was.Run.Failed() {
			had := s.entry(was, m.Path, sum).Notes
			for _, notes := range []map[string]string{r.Notes, i.notes} {
				if slices.ContainsFunc(slices.Collect(maps.Keys(notes)), func(k string) bool { return had[k] != notes[k] }) {
					r.Unshown = append(r.Unshown, Unshown{m.Path, was.Arrival})
					break
				}
			}
		}
		if !i.piped && firstWith(all, m.Path, sum) == nil { // new bytes, or known ones under a new name
			if m.Loaded = downloadedFrom(i.from); !i.aside {
				m.Origin = i.from
			}
		}
		if how := failed[sum]; how != "" && r.Run == nil && failure(nil, r.Notes) == "" {
			r.Doubtful = fmt.Sprintf("%s: the same bytes were printed by a command that failed: %s", m.Path, how)
		}
		r.Set = append(r.Set, m)
		if was := names[sum]; r.Run == nil && m.Bytes > 0 && len(was) > 0 && !slices.Contains(was, m.Path) {
			r.Renamed++
			r.Before = was[0]
		}
		r.Refs = append(r.Refs, reference(s.Name, m.Path, sum))
	}
	if x := r.Run; x != nil && x.Script != nil && x.Script.Path != "" {
		m, _, err := keep(input{from: r.script.from, path: x.Script.Path, piped: true})
		if err != nil {
			return err
		}
		x.Script.At = m.At
	}
	r.Handed = len(in)
	order := inOrder(all)
	now := s.current(all)
	small, clash := 0, 0
	for i, m := range r.Set {
		was, ok := now[m.Path]
		if ok && (r.backfill() || r.read(m).Before(r.Taken)) && r.read(m).Before(was.by.read(was.Member)) {
			if was.SHA256 != m.SHA256 && r.Run == nil {
				r.Older = append(r.Older, m.Path)
			}
			continue // an older version of this one may well be smaller
		}
		if i == 0 && r.Run != nil { // a failed one lies under failed/, the good one under the name itself
			had, found := now[strings.TrimPrefix(m.Path, failedFolder+"/")]
			r.good = found && s.sound(had.by)
		}
		if ok && was.SHA256 != m.SHA256 {
			if r.Versions++; r.Run == nil && r.Notes["from"]+m.Notes["from"] == "" && s.entry(was.by, m.Path, was.SHA256).Notes["from"] != "" {
				r.NoFrom = append(r.NoFrom, m.Path)
			}
		}
		if ok && r.Run == nil && !was.by.Run.Failed() && m.Bytes*2 < was.Bytes { // the output of a command is often smaller, and how it ended says whether to believe it
			r.Set[i].Shrunk = true
			small++
		}
		if ok && !r.Run.Failed() && !was.by.Run.Failed() && r.Covers != "" && was.by.Covers != "" && m.SHA256 != was.SHA256 {
			a, b, _ := ParsePeriod(r.Covers, s.Loc)
			c, d, _ := ParsePeriod(was.by.Covers, was.by.zone(s))
			if !a.Before(d) || !c.Before(b) {
				clash++
			}
		}
	}
	r.doubt(shrunk, small)
	r.doubt("period-taken", clash)
	if !r.Partial && len(r.Failed) == 0 {
		r.doubt("emptied", s.emptied(r, order))
	}
	return nil
}

// emptied compares each folder that was handed over with the last time it was, inner folders too.
// Inner ones count from four files on, because small ones come and go.
func (s *Source) emptied(r *Record, order []*arrival) (n int) {
	is := folders(r.Set)
	for _, root := range r.Folders {
		for i := len(order) - 1; i >= 0; i-- {
			a := order[i]
			if a.Partial || len(a.Failed) > 0 || !slices.Contains(a.Folders, root) {
				continue
			}
			if r.backfill() && r.Taken.Before(a.Taken) {
				break // an older state may well be smaller
			}
			for f, was := range folders(a.Set) {
				if (f == root || strings.HasPrefix(f, root+"/") && was >= 4) && is[f]*2 < was {
					n++
				}
			}
			break
		}
	}
	return n
}

// folders counts the files under each folder, at any depth.
func folders(set []Member) map[string]int {
	out := map[string]int{}
	for _, m := range set {
		for f := path.Dir(m.Path); f != "."; f = path.Dir(f) {
			out[f]++
		}
	}
	return out
}

// next gives the number of the arrival to come and the hash of the record before it, or why none can.
func (s *Source) next(all []*arrival) (n int, previous string, err error) {
	n, previous = max(s.lastNumber, s.own*perComputer)+1, s.lastSum
	for _, a := range all {
		if a.raw != nil && a.Declared.Kind != s.Kind {
			return 0, "", fmt.Errorf("this source holds %s, and its declaration now says %s; that cannot change, declare a new source instead. %s", a.Declared.Kind, s.Kind, nothingStored)
		}
		if a.Arrival >= n && s.computer(a.Arrival) == s.own { // .last is gone or behind; what is on disk wins
			n, previous = a.Arrival+1, ""
			if a.raw != nil {
				previous = hash(a.raw)
			}
		}
	}
	if top := s.tops(all)[s.own]; top >= n { // lost here, but another computer had seen it: its number is not given twice
		n, previous = top+1, ""
	}
	if x := s.ahead(all); x > 0 {
		return 0, "", fmt.Errorf("%s has a line for arrival %d, which does not exist yet; correct it first. %s", filepath.Base(s.yaml()), x, nothingStored)
	}
	return n, previous, nil
}

// Unshown is a file whose bytes were kept before under this name, with other notes: those are shown.
type Unshown struct {
	Path    string
	Arrival int
}

// unsaid notes what later nobody can tell: where a file is from, and who stored it. A source with periods has both in its
// declaration, and of what a command printed the command is kept.
func (r *Record) unsaid(s *Source) {
	if s.Every != "none" || len(r.Set) == 0 {
		return
	}
	if r.Run == nil && r.Notes["from"] == "" && slices.ContainsFunc(r.Set, func(m Member) bool { return m.Notes["from"] == "" }) {
		r.Unsaid = append(r.Unsaid, "from")
	}
	if r.By == "" {
		r.Unsaid = append(r.Unsaid, "by")
	}
}
