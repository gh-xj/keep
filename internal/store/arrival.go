package store

import (
	"bufio"
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Member is one file of a set. At says where its bytes are, relative to arrivals/.
type Member struct {
	Path     string            `json:"path"`
	Modified time.Time         `json:"modified"`
	At       string            `json:"at"`
	SHA256   string            `json:"sha256"`
	Bytes    int64             `json:"bytes"`
	Shrunk   bool              `json:"shrunk,omitempty"`
	Was      string            `json:"was,omitempty"`             // moved here: SOURCE/NAME as it was cited before
	Outside  bool              `json:"outside,omitempty"`         // too large for the project; a link stands in its place
	Notes    map[string]string `json:"notes,omitempty"`           // put --list; they go before those of the arrival
	Origin   string            `json:"origin,omitempty"`          // new bytes or a new name: the path it was read from
	Loaded   []string          `json:"downloaded_from,omitempty"` // and the addresses macOS noted on the file
}

// Doubt is why an arrival was marked. The words are made from the code when they are printed.
type Doubt struct {
	Code  string `json:"code,omitempty"`
	What  string `json:"what,omitempty"` // a sentence for which there is no code, as a record before 0.6.0 can hold
	Count int    `json:"count"`
}

const shrunk = "shrunk"

// doubts has the words of each code. A code and its words stay for good: records before 0.6.0 hold the words.
var doubts = map[string]string{
	shrunk:            "files that came back at less than half their size",
	"emptied":         "folders that came back with less than half their files",
	"period-taken":    "files under a name that stands for another period already, so only the newest can be read back; void this, rename them and hand them over again",
	"old-parts":       "parts of an old export that could not be read",
	"unreadable-rows": "rows without a readable id or time",
	"future-rows":     "rows dated after they were read",
	"id-twice":        "items handed over twice in different words, so id may not name a row",
}

func (d *Doubt) UnmarshalJSON(b []byte) error {
	type plain Doubt
	err := json.Unmarshal(b, (*plain)(d))
	for code, words := range doubts {
		if d.What == words {
			d.Code, d.What = code, ""
		}
	}
	return err
}

// Text is what a person is told.
func (d Doubt) Text() string { return cmp.Or(d.What, doubts[d.Code], d.Code) }

type Declared struct {
	Kind  string   `json:"kind"`
	Every string   `json:"every"`
	Due   string   `json:"due,omitempty"`
	Quiet string   `json:"quiet,omitempty"`
	From  string   `json:"from,omitempty"`
	Zone  string   `json:"zone"`
	ID    []string `json:"id,omitempty"`
	Time  string   `json:"time,omitempty"`
}

// Record is one record.json. It is written once, together with the files it describes.
type Record struct {
	Arrival  int       `json:"arrival"`
	Source   string    `json:"source"`
	Put      time.Time `json:"put"`
	Taken    time.Time `json:"taken"`
	Declared Declared  `json:"declared"`
	Covers   string    `json:"covers,omitempty"`
	Nothing  bool      `json:"nothing,omitempty"` // put --nothing was said; check decides whether it counts
	Failed   []string  `json:"failed,omitempty"`
	Partial  bool      `json:"partial,omitempty"`
	Folders  []string  `json:"folders,omitempty"` // files: the folders handed over, also empty ones
	Handed   int       `json:"handed"`
	Kept     int       `json:"kept"`
	Versions int       `json:"new_versions,omitempty"`
	Doubts   []Doubt   `json:"doubts,omitempty"`
	Set      []Member  `json:"set,omitempty"`
	Looks    []Look    `json:"looks,omitempty"` // put --saw
	Run      *Run      `json:"run,omitempty"`   // keep run
	Sums     string    `json:"sums"`
	Previous string    `json:"previous,omitempty"`

	Format      int               `json:"format,omitempty"` // see newestFormat; missing before 0.3.0, which wrote 1 without the fields below
	By          string            `json:"by,omitempty"`
	Program     string            `json:"program,omitempty"`
	Machine     string            `json:"machine,omitempty"`
	Notes       map[string]string `json:"notes,omitempty"`
	Declaration string            `json:"declaration,omitempty"`       // source.yaml as it was, when it was not the one before
	After       []int             `json:"after,omitempty"`             // a project: the newest arrival of each other computer that was here whole
	TakenFrom   string            `json:"taken_from,omitempty"`        // file: nobody said when it was read, each file goes by its own time
	Unasked     []Unasked         `json:"not_compared_with,omitempty"` // a project: sources whose files may have to stay out of it, and that could not be read

	Said    *Said    `json:"-"` // keep run
	script  *input   // keep run: the file with the commands
	good    bool     // keep run: there was a good version already
	dry     bool     // put --dry-run
	Refs    []string `json:"-"` // how to cite what was handed over
	Renamed int      `json:"-"` // files among them that were kept before under another name
	Before  string   `json:"-"` // the first name of the last one of them

	Yaml     string            `json:"-"` // the file with the declaration
	outside  string            // where the large files of a project are built
	large    bool              // there are some
	built    map[string]string // each of them, as it is called in that folder, with its hash
	moved    string            // and where they were put, until the arrival itself is in place
	killed   bool              // what lies under this very number in the folder for large files was left by a put of this project that was killed
	asked    bool              // a dry run has heard that the folder for large files is free for it: what was left there is read once
	Aside    string            `json:"-"` // put: where that was moved to, so that the files of this arrival can stand there
	Doubtful string            `json:"-"` // put: a file of which all that is known is a command that failed: its name, and how

	Unshown []Unshown   `json:"-"` // files that came with a note latest will not show
	Filled  *time.Time  `json:"-"` // put: up to when check will count its period, nil if not at all
	Counts  bool        `json:"-"` // put: check counts its "nothing"
	TooLong bool        `json:"-"` // put: for longer than quiet there was only "nothing", so check rings
	Unsaid  []string    `json:"-"` // from, by: what was kept by hand and does not say so
	Days    []time.Time `json:"-"` // put --taken file: the oldest and the newest time that was taken
	NoGit   string      `json:"-"` // put: git is not to be used here, and why it was stored all the same
	OffList string      `json:"-"` // put into a project: it is not on the list of this computer, and what to write there by hand
	Twice   []string    `json:"-"` // put: names under which the same bytes were handed over more than once
	Older   []string    `json:"-"` // put: names of which something newer was here already
	Ahead   time.Time   `json:"-"` // put --taken file: a time of a file that is still to come
	NoFrom  []string    `json:"-"` // files whose version before has a note from, and this one has none
	Unread  string      `json:"-"` // put: where the first row without a readable id or time is, and what it lacks

	ToCommit string `json:"-"` // put into a project: the line that adds to git what is new there
}

type arrival struct {
	Record
	dir   string
	raw   []byte            // record.json as it is on disk
	sums  map[string]string // path under the arrival -> hash
	void  bool
	part  bool // sums is what the record says, because the list itself is only in the cloud
	newer bool // a later keep stored it: nothing in its record is used
}

// newestFormat is the highest format of a record that this program knows: 1, and 2 for the records of a project, whose
// numbers have a computer in them. A higher one means something else, so it is not guessed at.
const newestFormat = 2

// newerError is said instead of an answer that would need that record.
func (s *Source) newerError(n int) error {
	return ErrUnreached{fmt.Errorf("%s: arrival %d is stored by a newer keep; update this one", s.Name, n)}
}

// understood says that every arrival that counts can be read by this program.
func (s *Source) understood(all []*arrival) error {
	for _, a := range all {
		if a.newer && !a.void {
			return s.newerError(a.Arrival)
		}
	}
	return nil
}

var numberRule = regexp.MustCompile(`^\d{6,}$`)

func number(n int) string { return fmt.Sprintf("%06d", n) }

func (s *Source) arrivalsDir() string { return filepath.Join(s.Folder, "arrivals") }

// problem is something wrong with what is kept; arrival 0 means the source as a whole.
type problem struct {
	arrival int
	text    string
}

// load reads every record. What cannot be read is a problem, never a reason to stop.
// It takes no lock, so when a put finished in between, it reads again.
func (s *Source) load() (all []*arrival, bad []problem, err error) {
	for try := 0; ; try++ {
		before, _ := os.ReadFile(s.lastPath())
		s.others = s.lasts()
		delete(s.others, s.own)
		if all, bad, err = s.loadOnce(); err != nil {
			return nil, nil, err
		}
		settled := s.readLast(all)
		if s.project {
			byTime(all)
			s.outside = map[string]bool{}
			for _, a := range append(all[:len(all):len(all)], s.clouded...) {
				for _, m := range a.Set {
					if m.Outside {
						s.outside[m.At] = true
					}
				}
				for rel := range a.sums { // its record is in the cloud and cannot say so; keep makes a link for nothing else
					if to, _ := os.Readlink(filepath.Join(a.dir, filepath.FromSlash(rel))); a.raw == nil && !a.newer && to != "" {
						s.outside[number(a.Arrival)+"/"+rel] = true
					}
				}
			}
		}
		if after, _ := os.ReadFile(s.lastPath()); try == 3 || settled && bytes.Equal(before, after) {
			return all, bad, nil
		}
	}
}

// ReadRecord reads the record or the list of files of an arrival. When it is only in the cloud, it is fetched first.
var ReadRecord = os.ReadFile

// slots is how many of them are read at once: a cloud that is asked for one after the other takes a second for each.
var slots = make(chan struct{}, 8)

type texts struct {
	record, sums     []byte
	noRecord, noSums error
}

// readTexts gives them in the order of the entries.
func (s *Source) readTexts(entries []fs.DirEntry) []texts {
	out, done := make([]texts, len(entries)), sync.WaitGroup{}
	for i, e := range entries {
		if !e.IsDir() || !numberRule.MatchString(e.Name()) {
			continue
		}
		slots <- struct{}{}
		done.Go(func() {
			defer func() { <-slots }()
			dir := filepath.Join(s.arrivalsDir(), e.Name())
			out[i].record, out[i].noRecord = ReadRecord(filepath.Join(dir, "record.json"))
			out[i].sums, out[i].noSums = ReadRecord(filepath.Join(dir, "SHA256SUMS"))
		})
	}
	done.Wait()
	return out
}

// inCloud notes an arrival whose record or list of files is only in the cloud, where this program cannot read it. That is no
// loss, but its files can be lost all the same: what can be known of them is looked at. It gives what is wrong at once, or "".
func (s *Source) inCloud(a *arrival, t texts) (wrong string) {
	n, list := a.Arrival, filepath.Join(a.dir, "SHA256SUMS")
	if n == 0 {
		n, _ = strconv.Atoi(filepath.Base(a.dir))
		a.Record, a.raw = Record{Arrival: n}, nil
	}
	switch {
	case t.noSums == nil:
		a.sums = parseSums(t.sums)
	case s.onlyCloud(list):
		a.part, a.sums = true, map[string]string{}
		set := a.Set
		if a.Run != nil && a.Run.Script != nil {
			set = append(set[:len(set):len(set)], Member{At: a.Run.Script.At, SHA256: a.Run.Script.SHA256})
		}
		for _, m := range set {
			if rel, own := strings.CutPrefix(m.At, number(n)+"/"); own {
				a.sums[rel] = m.SHA256
			}
		}
		if i, err := os.Stat(list); err == nil && i.Size() > 0 && len(a.sums) == 0 && !a.holds() {
			wrong = "its files are gone" // the list has something in it
		}
	default:
		wrong = "its list of files was changed or is gone"
	}
	s.coming[n] = true
	if s.halfHere(a, wrong != "") {
		return ""
	}
	s.cloud[n] = true
	s.clouded = append(s.clouded, a)
	return wrong
}

// holds says that there is any file beside the record and the list.
func (a *arrival) holds() (yes bool) {
	_ = filepath.WalkDir(a.dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && !litter(d.Name()) && p != filepath.Join(a.dir, "record.json") && p != filepath.Join(a.dir, "SHA256SUMS") {
			yes = true
			return fs.SkipAll
		}
		return nil
	})
	return yes
}

func (s *Source) loadOnce() (all []*arrival, bad []problem, err error) {
	s.coming, s.cloud, s.clouded = map[int]bool{}, map[int]bool{}, nil
	entries, err := os.ReadDir(s.arrivalsDir())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	texts := s.readTexts(entries)
	for i, e := range entries {
		if litter(e.Name()) {
			continue
		}
		n, _ := strconv.Atoi(e.Name())
		if !e.IsDir() || !numberRule.MatchString(e.Name()) || number(n) != e.Name() {
			bad = append(bad, problem{0, "something in arrivals/ was not put there by keep"})
			continue
		}
		a := &arrival{dir: filepath.Join(s.arrivalsDir(), e.Name()), void: s.voided(n)}
		a.raw, err = texts[i].record, texts[i].noRecord
		if err != nil && s.onlyCloud(filepath.Join(a.dir, "record.json")) {
			if why := s.inCloud(a, texts[i]); why != "" {
				bad = append(bad, problem{n, why})
			}
			continue
		}
		var head struct {
			Put    time.Time `json:"put"`
			Format int       `json:"format"`
		}
		if err == nil {
			_ = json.Unmarshal(a.raw, &head)
		}
		if head.Format > newestFormat {
			b := texts[i].sums // other arrivals may point at these bytes
			a.Record, a.raw, a.sums, a.newer = Record{Arrival: n, Put: head.Put}, nil, parseSums(b), true
			all = append(all, a)
			continue
		}
		if err == nil {
			err = json.Unmarshal(a.raw, &a.Record)
		}
		if err == nil && a.Arrival != n {
			err = errors.New("wrong number")
		}
		if r := a.Run; err == nil && r != nil && !r.Failed() && strings.HasPrefix(a.Program, "keep 0.5.0") && len(a.Set) == 2 && a.Set[0].Bytes == 0 && a.Set[1].Path == a.Set[0].Path+stderrExt {
			r.NoAnswer, a.Partial = true, true // 0.5.0 took it for an answer
		}
		a.Arrival = n
		// Nothing but its .last vouches for the newest of another computer: while that is new, a record that does not fit is on its way.
		if l := s.others[s.computer(n)]; err == nil && !a.void && n == l.number && s.computer(n) != movedIn && s.young(l.at) && hash(a.raw) != l.sum {
			s.coming[n] = true
			continue
		}
		if err != nil && s.halfHere(a, true) {
			s.coming[n] = true
			continue
		}
		if err != nil {
			bad = append(bad, problem{n, "its record cannot be read"})
			a.Record = Record{Arrival: n}
			a.raw = nil
			all = append(all, a)
			continue
		}
		b, err := texts[i].sums, texts[i].noSums
		if err != nil && s.onlyCloud(filepath.Join(a.dir, "SHA256SUMS")) {
			if why := s.inCloud(a, texts[i]); why != "" {
				bad = append(bad, problem{n, why})
			}
			continue
		}
		a.sums = parseSums(b)
		if wrong := err != nil || hash(b) != a.Sums; s.halfHere(a, wrong) {
			s.coming[n] = true
			continue
		} else if wrong {
			bad = append(bad, problem{n, "its list of files was changed or is gone"})
		}
		all = append(all, a)
	}
	return all, bad, nil
}

// zone is where the times of this arrival were counted when it came in.
func (a *arrival) zone(s *Source) *time.Location {
	if l, err := time.LoadLocation(a.Declared.Zone); err == nil && a.Declared.Zone != "" {
		return l
	}
	return s.Loc
}

// litter is what macOS leaves in any folder; ._ files stand next to each file on ExFAT and FAT disks.
func litter(name string) bool { return name == ".DS_Store" || strings.HasPrefix(name, "._") }

// The number and the record hash of the newest arrival are also kept in .last, outside arrivals/,
// because nothing after it vouches for the newest one. It is the only thing keep rewrites, and it
// is written before the arrival is moved into place: a put that was killed in between has left its
// arrival in .incoming/, so an interrupted put and a lost arrival never look the same.
func (s *Source) lastPath() string {
	if s.project {
		return filepath.Join(s.Folder, fmt.Sprintf(".last-%d", s.own))
	}
	return filepath.Join(s.Folder, ".last")
}

func (s *Source) staged(n int) string { return filepath.Join(s.stage, number(n)) }

// readLast fills lastNumber and lastSum. It gives false when .last names an arrival that is neither
// in place nor left behind: lost, or moved into place since the folder was read.
func (s *Source) readLast(all []*arrival) (settled bool) {
	s.lastNumber, s.lastSum, s.interrupted = 0, "", false
	b, err := os.ReadFile(s.lastPath())
	if err != nil {
		return true
	}
	_, _ = fmt.Sscanf(string(b), "%d %s", &s.lastNumber, &s.lastSum)
	if s.lastNumber == 0 || slices.ContainsFunc(all, func(a *arrival) bool { return a.Arrival >= s.lastNumber && s.computer(a.Arrival) == s.own }) {
		return true
	}
	var r Record
	raw, err := os.ReadFile(filepath.Join(s.staged(s.lastNumber), "record.json"))
	if err != nil || hash(raw) != s.lastSum || json.Unmarshal(raw, &r) != nil {
		return false
	}
	s.lastNumber, s.lastSum, s.interrupted = s.lastNumber-1, r.Previous, true
	return true
}

func (s *Source) setLast(n int, sum string) error {
	tmp := filepath.Join(s.stage, "last")
	if err := os.Remove(tmp); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := writeNew(tmp, []byte(strings.TrimSpace(number(n)+" "+sum+" "+s.id)+"\n"), 0o600); err != nil {
		return err
	}
	return errors.Join(os.Rename(tmp, s.lastPath()), syncDir(s.Folder))
}

// missing lists the numbers that should be there and are not, void ones apart.
func (s *Source) missing(all []*arrival) (lost, void []int) {
	have := map[int]*arrival{}
	for _, a := range all {
		have[a.Arrival] = a
	}
	named := map[int]time.Time{} // since when a record that is here says that another one was there
	for _, a := range all {
		for _, n := range a.After {
			if have[n] != nil {
				continue
			}
			if i, err := os.Stat(a.dir); err == nil && (named[n].IsZero() || i.ModTime().Before(named[n])) {
				named[n] = i.ModTime()
			}
		}
	}
	tops := s.tops(all)
	for _, c := range slices.Sorted(maps.Keys(tops)) {
		var since time.Time // of what comes after the gap, that is when it was stored
		for n := tops[c]; n > c*perComputer; n-- {
			if l := s.others[c]; l.number == n && (named[n].IsZero() || l.at.Before(named[n])) {
				named[n] = l.at
			}
			if t := named[n]; !t.IsZero() && (since.IsZero() || t.Before(since)) {
				since = t
			}
			switch {
			case have[n] != nil:
				since = have[n].Put
			case s.voided(n):
				void = append(void, n)
			case s.coming[n]:
			case c != s.own && c != 0 && c != movedIn && s.young(since):
				s.coming[n] = true
			default:
				lost = append(lost, n)
			}
		}
	}
	slices.Sort(lost)
	slices.Sort(void)
	return lost, void
}

// unsure gives a reason why nobody can say what is current, or "".
func (s *Source) unsure(all []*arrival, bad []problem) string {
	mine, _ := s.troubles(all, bad)
	return mine
}

// sure says that nothing is missing or damaged, whoever stored it.
func (s *Source) sure(all []*arrival, bad []problem) bool {
	mine, others := s.troubles(all, bad)
	return mine+others == ""
}

// troubles gives the first reason why nobody can say what is current. For what another computer stored it is only a warning:
// this one can do nothing about it, and what it holds itself is still there.
func (s *Source) troubles(all []*arrival, bad []problem) (mine, others string) {
	say := func(n int, text string) {
		if s.project && s.computer(n) != s.own {
			others = cmp.Or(others, fmt.Sprintf(text, n))
		} else {
			mine = cmp.Or(mine, fmt.Sprintf(text, n))
		}
	}
	for _, p := range bad {
		if p.arrival > 0 && !s.voided(p.arrival) {
			say(p.arrival, "arrival %d: "+p.text)
		}
	}
	lost, _ := s.missing(all)
	for _, n := range lost {
		say(n, "arrival %d is missing")
	}
	for _, n := range s.edited(all) {
		say(n, "arrival %d: its record was changed")
	}
	for _, n := range slices.Sorted(maps.Keys(s.cloud)) {
		say(n, "arrival %d is only in the cloud, and this program cannot read it")
	}
	if n := len(s.coming) - len(s.cloud); n > 0 {
		others = cmp.Or(others, fmt.Sprintf("not here whole yet: %d arrivals of another computer", n))
	}
	return mine, others
}

// edited lists the arrivals whose record is not the one the next arrival, or .last, vouches for.
func (s *Source) edited(all []*arrival) (out []int) {
	have := map[int]*arrival{}
	all = append(all[:len(all):len(all)], s.clouded...) // the record can be here when the list of files is not
	for _, a := range all {
		have[a.Arrival] = a
	}
	for _, a := range all {
		if a.raw == nil || a.void {
			continue
		}
		want := ""
		if next := have[a.Arrival+1]; next != nil && next.raw != nil {
			want = next.Previous
		} else if a.Arrival == s.lastNumber {
			want = s.lastSum
		} else if l := s.others[s.computer(a.Arrival)]; a.Arrival == l.number && (s.computer(a.Arrival) == movedIn || !s.young(l.at)) {
			want = l.sum
		}
		if want != "" && want != hash(a.raw) {
			out = append(out, a.Arrival)
		}
	}
	return out
}

// covering gives the periods that count. An arrival fills its period only when it was read whole and
// at least one of its files was not already the proof of another period.
func (s *Source) covering(all []*arrival) (out []span) {
	for _, a := range s.proofs(all) {
		out = append(out, a.span)
	}
	return out
}

type proof struct {
	*arrival
	span
}

func (s *Source) proofs(all []*arrival) (out []proof) {
	used := map[string]bool{}
	for _, a := range all {
		if a.void || a.raw == nil || a.Covers == "" || a.Partial || len(a.Failed) > 0 {
			continue
		}
		fresh := false
		for _, m := range a.Set {
			fresh = fresh || m.Bytes > 0 && !used[m.SHA256]
		}
		from, to, err := ParsePeriod(a.Covers, a.zone(s))
		if !fresh || err != nil {
			continue
		}
		for _, m := range a.Set {
			used[m.SHA256] = true
		}
		if to.After(a.Taken) {
			to = a.Taken
		}
		out = append(out, proof{a, span{from, to}})
	}
	return out
}

// fill says in the record up to when its period will count, by the rule of check itself.
func (s *Source) fill(r *Record, all []*arrival) {
	if r.Covers == "" {
		return
	}
	now := &arrival{Record: *r, raw: []byte{'{'}}
	p := s.proofs(append(slices.Clone(all), now))
	from, _, err := ParsePeriod(r.Covers, s.Loc)
	if r.Counts && err == nil {
		mine := s.nothings([]*arrival{now})[0]
		r.Filled = &mine.to
		var had []span
		for _, x := range p {
			had = append(had, x.span)
		}
		nothing := s.nothings(append(slices.Clone(all), now))
		for _, x := range onlySaid(append(had, s.restarts(had, nothing, time.Time{})...), nothing, time.Time{}) {
			r.TooLong = r.TooLong || s.tooLong(x) && !mine.from.Before(x.from) && mine.from.Before(x.to)
		}
		return
	}
	for i, x := range p { // the same again: an earlier arrival shows that period already
		if err == nil && (x.arrival == now || !r.Partial && len(r.Failed) == 0 && !x.from.After(from) && x.to.After(from)) && (r.Filled == nil || x.to.After(*r.Filled)) {
			r.Filled = &p[i].to
		}
	}
}

// backfill says that the moment of reading was given with --taken.
func (r *Record) backfill() bool { return !r.Taken.Equal(r.Put) }

// inOrder gives the arrivals that count for reading, oldest reading of the source first. An arrival
// read when it was stored comes after every such arrival before it, whatever the clock said.
func inOrder(all []*arrival) []*arrival {
	out, _ := ordered(all)
	return out
}

func ordered(all []*arrival) (out []*arrival, key map[*arrival]time.Time) {
	key = map[*arrival]time.Time{}
	var newest time.Time
	for _, a := range all {
		if a.void || a.raw == nil {
			continue
		}
		key[a] = a.Taken
		if !a.backfill() {
			if a.Taken.Before(newest) {
				key[a] = newest
			}
			newest = key[a]
		}
		out = append(out, a)
	}
	sort.SliceStable(out, func(i, j int) bool { return key[out[i]].Before(key[out[j]]) })
	return out, key
}

func hash(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func hashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// readKept reads a kept file and refuses to hand on bytes that are not the ones that were stored.
func (a *arrival) readKept(path string) ([]byte, error) {
	b, err := os.ReadFile(filepath.Join(a.dir, filepath.FromSlash(path)))
	if err != nil || hash(b) != a.sums[path] {
		return nil, errDamaged(a.Arrival)
	}
	return b, nil
}

func errDamaged(arrival int) error {
	return fmt.Errorf("arrival %d: a kept file is missing or was changed; run keep check", arrival)
}

// The format of shasum: a name with a newline or a backslash is escaped and the line starts with a backslash.
var escape = strings.NewReplacer("\\", "\\\\", "\n", "\\n", "\r", "\\r")
var unescape = strings.NewReplacer("\\\\", "\\", "\\n", "\n", "\\r", "\r")

func formatSums(m map[string]string) []byte {
	paths := make([]string, 0, len(m))
	for p := range m {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	var b bytes.Buffer
	for _, p := range paths {
		if e := escape.Replace(p); e != p {
			fmt.Fprintf(&b, "\\%s  %s\n", m[p], e)
		} else {
			fmt.Fprintf(&b, "%s  %s\n", m[p], p)
		}
	}
	return b.Bytes()
}

func parseSums(b []byte) map[string]string {
	m := map[string]string{}
	sc := bufio.NewScanner(bytes.NewReader(b))
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		l := sc.Text()
		esc := strings.HasPrefix(l, "\\")
		h, p, ok := strings.Cut(strings.TrimPrefix(l, "\\"), "  ")
		if !ok {
			continue
		}
		if esc {
			p = unescape.Replace(p)
		}
		m[p] = h
	}
	return m
}

// Early says when the source was read, if the period was not over by then: what came later cannot be in it.
func (r *Record) Early() string {
	zone, err := time.LoadLocation(r.Declared.Zone)
	if err != nil || r.Filled == nil {
		return ""
	}
	if _, to, err := ParsePeriod(r.Covers, zone); err != nil || !r.Filled.Before(to) || to.Sub(*r.Filled) <= time.Second { // --taken DAY is the last second of it
		return ""
	}
	return r.Filled.In(zone).Format("2006-01-02 15:04")
}
