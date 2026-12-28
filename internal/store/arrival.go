package store

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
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
	Notes    map[string]string `json:"notes,omitempty"`           // put --list; they go before those of the arrival
	Origin   string            `json:"origin,omitempty"`          // new bytes or a new name: the path it was read from
	Loaded   []string          `json:"downloaded_from,omitempty"` // and the addresses macOS noted on the file
}

type Doubt struct {
	What  string `json:"what"`
	Count int    `json:"count"`
}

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
	Arrival   int       `json:"arrival"`
	Source    string    `json:"source"`
	Put       time.Time `json:"put"`
	Taken     time.Time `json:"taken"`
	Declared  Declared  `json:"declared"`
	Covers    string    `json:"covers,omitempty"`
	Nothing   bool      `json:"nothing,omitempty"` // files with a quiet: there was nothing in that period
	Failed    []string  `json:"failed,omitempty"`
	Partial   bool      `json:"partial,omitempty"`
	Folders   []string  `json:"folders,omitempty"` // files: the folders handed over, also empty ones
	Handed    int       `json:"handed"`
	Kept      int       `json:"kept"`
	Versions  int       `json:"new_versions,omitempty"`
	Doubts    []Doubt   `json:"doubts,omitempty"`
	Set       []Member  `json:"set,omitempty"`
	Looks     []Look    `json:"looks,omitempty"` // put --saw
	Pointers  *Pointers `json:"pointers,omitempty"`
	Run       *Run      `json:"run,omitempty"`            // keep run
	NotALogin []Waiver  `json:"not_a_login,omitempty"`    // put --not-a-login
	MayHold   []string  `json:"may_hold_login,omitempty"` // fields that are named like a login, and were stored
	Sums      string    `json:"sums"`
	Previous  string    `json:"previous,omitempty"`

	Format      int               `json:"format,omitempty"` // 1; missing before 0.3.0, which wrote the same without the fields below
	By          string            `json:"by,omitempty"`
	Program     string            `json:"program,omitempty"`
	Machine     string            `json:"machine,omitempty"`
	Notes       map[string]string `json:"notes,omitempty"`
	Declaration string            `json:"declaration,omitempty"` // source.yaml as it was, when it was not the one before

	Said    *Said    `json:"-"` // keep run
	script  *input   // keep run: the file with the commands
	good    bool     // keep run: there was a good version already
	dry     bool     // put --dry-run
	Refs    []string `json:"-"` // how to cite what was handed over
	Renamed int      `json:"-"` // files among them that were kept before under another name
	Before  string   `json:"-"` // the first name of the last one of them

	Unshown  []Unshown  `json:"-"` // files that came with a note latest will not show
	Filled   *time.Time `json:"-"` // put: up to when check will count its period, nil if not at all
	TooLong  bool       `json:"-"` // put: for longer than quiet there was only "nothing", so check rings
	NoFrom   []string   `json:"-"` // files whose version before has a note from, and this one has none
	MayIn    []string   `json:"-"` // put: the files that these fields are in
	Unread   string     `json:"-"` // put: where the first row without a readable id or time is, and what it lacks
	Unwaived []string   `json:"-"` // put --not-a-login: names that nothing needed
}

type arrival struct {
	Record
	dir  string
	raw  []byte            // record.json as it is on disk
	sums map[string]string // path under the arrival -> hash
	void bool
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
		if all, bad, err = s.loadOnce(); err != nil {
			return nil, nil, err
		}
		settled := s.readLast(all)
		if after, _ := os.ReadFile(s.lastPath()); try == 3 || settled && bytes.Equal(before, after) {
			return all, bad, nil
		}
	}
}

func (s *Source) loadOnce() (all []*arrival, bad []problem, err error) {
	entries, err := os.ReadDir(s.arrivalsDir())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	for _, e := range entries {
		if litter(e.Name()) {
			continue
		}
		n, _ := strconv.Atoi(e.Name())
		if !e.IsDir() || !numberRule.MatchString(e.Name()) || number(n) != e.Name() {
			bad = append(bad, problem{0, "something in arrivals/ was not put there by keep"})
			continue
		}
		a := &arrival{dir: filepath.Join(s.arrivalsDir(), e.Name()), void: s.voided(n)}
		a.raw, err = os.ReadFile(filepath.Join(a.dir, "record.json"))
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
		if err != nil {
			bad = append(bad, problem{n, "its record cannot be read"})
			a.Record = Record{Arrival: n}
			a.raw = nil
			all = append(all, a)
			continue
		}
		b, err := os.ReadFile(filepath.Join(a.dir, "SHA256SUMS"))
		if err != nil || hash(b) != a.Sums {
			bad = append(bad, problem{n, "its list of files was changed or is gone"})
		}
		a.sums = parseSums(b)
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
func (s *Source) lastPath() string { return filepath.Join(s.Folder, ".last") }

func (s *Source) staged(n int) string { return filepath.Join(s.Folder, ".incoming", number(n)) }

// readLast fills lastNumber and lastSum. It gives false when .last names an arrival that is neither
// in place nor left behind: lost, or moved into place since the folder was read.
func (s *Source) readLast(all []*arrival) (settled bool) {
	s.lastNumber, s.lastSum, s.interrupted = 0, "", false
	b, err := os.ReadFile(s.lastPath())
	if err != nil {
		return true
	}
	_, _ = fmt.Sscanf(string(b), "%d %s", &s.lastNumber, &s.lastSum)
	if len(all) > 0 && all[len(all)-1].Arrival >= s.lastNumber || s.lastNumber == 0 {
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
	tmp := filepath.Join(s.Folder, ".incoming", "last")
	if err := os.Remove(tmp); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := writeNew(tmp, []byte(fmt.Sprintf("%s %s\n", number(n), sum)), 0o600); err != nil {
		return err
	}
	return errors.Join(os.Rename(tmp, s.lastPath()), syncDir(s.Folder))
}

// missing lists the numbers that should be there and are not, void ones apart.
func (s *Source) missing(all []*arrival) (lost, void []int) {
	have := map[int]bool{}
	top := s.lastNumber
	for _, a := range all {
		have[a.Arrival] = true
		top = max(top, a.Arrival)
	}
	for n := 1; n <= top; n++ {
		if !have[n] && s.voided(n) {
			void = append(void, n)
		} else if !have[n] {
			lost = append(lost, n)
		}
	}
	return lost, void
}

// unsure gives a reason why nobody can say what is current, or "".
func (s *Source) unsure(all []*arrival, bad []problem) string {
	for _, p := range bad {
		if p.arrival > 0 && !s.voided(p.arrival) {
			return fmt.Sprintf("arrival %d: %s", p.arrival, p.text)
		}
	}
	if lost, _ := s.missing(all); len(lost) > 0 {
		return fmt.Sprintf("arrival %d is missing", lost[0])
	}
	if n := s.edited(all); len(n) > 0 {
		return fmt.Sprintf("arrival %d: its record was changed", n[0])
	}
	return ""
}

// edited lists the arrivals whose record is not the one the next arrival, or .last, vouches for.
func (s *Source) edited(all []*arrival) (out []int) {
	for i, a := range all {
		if a.raw == nil || a.void {
			continue
		}
		want := ""
		if i+1 < len(all) && all[i+1].Arrival == a.Arrival+1 && all[i+1].raw != nil {
			want = all[i+1].Previous
		} else if a.Arrival == s.lastNumber {
			want = s.lastSum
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
	if r.Nothing && err == nil {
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
func inOrder(all []*arrival) (out []*arrival) {
	key := map[*arrival]time.Time{}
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
	return out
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
