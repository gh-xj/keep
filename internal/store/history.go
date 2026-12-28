package store

import (
	"fmt"
	"path/filepath"
	"slices"
	"time"
)

// Came is one arrival as it is listed: counts, times and marks. No name of a file or object (INV-15).
type Came struct {
	Source      string    `json:"source"`
	Arrival     int       `json:"arrival"`
	Put         time.Time `json:"put"`
	Taken       time.Time `json:"taken"`
	By          string    `json:"by,omitempty"`
	Covers      string    `json:"covers,omitempty"`
	Handed      int       `json:"handed"`
	Kept        int       `json:"kept"`
	NewVersions int       `json:"new_versions"`
	Failed      int       `json:"failed,omitempty"` // parts that could not be read
	Partial     bool      `json:"partial,omitempty"`
	Marked      []Doubt   `json:"marked,omitempty"`
	Explained   bool      `json:"explained,omitempty"`
	Void        bool      `json:"void,omitempty"`
	Nothing     bool      `json:"nothing,omitempty"` // somebody looked, and there was nothing
	Run         *Run      `json:"run,omitempty"`
	FailedRun   string    `json:"failed_command,omitempty"` // how the command failed whose refused output was handed over
	TakenFrom   string    `json:"taken_from,omitempty"`     // file, or perhaps file: see Entry
}

// Arrivals gives what a source was handed, oldest first. An arrival that cannot be read is an error.
func (h *Home) Arrivals(name string) (out []Came, err error) {
	s, err := h.Open(name)
	if err != nil {
		return nil, err
	}
	all, bad, err := s.load()
	if err != nil {
		return nil, ErrUnreached{err}
	}
	if err := s.understood(all); err != nil {
		return nil, err
	}
	for _, a := range all {
		out = append(out, Came{Source: s.Name, Arrival: a.Arrival, Put: a.Put.In(s.Loc), Taken: a.Taken.In(s.Loc), By: a.By, Covers: a.Covers,
			Handed: a.Handed, Kept: a.Kept, NewVersions: a.Versions, Failed: len(a.Failed), Partial: a.Partial, Marked: worded(a.Doubts),
			Explained: s.explains(a.Arrival), Void: a.void, Nothing: a.Handed == 0 && len(a.Failed) == 0 && !a.Partial, Run: a.Run, TakenFrom: a.dated()})
	}
	for i, a := range all {
		if a.Run == nil {
			out[i].FailedRun = failure(nil, a.Notes)
		}
		if a.Run != nil { // how it ended; its command line can hold the name of a file
			how := *a.Run
			how.Command, how.Cwd, how.Script = nil, "", nil
			out[i].Run = &how
		}
	}
	if len(bad) > 0 {
		err = fmt.Errorf("something in %s cannot be listed; run keep check %s", filepath.Join(s.Folder, "arrivals"), s.Name)
	}
	return out, err
}

// worded gives the marks with their words, for whoever reads the list.
func worded(marks []Doubt) []Doubt {
	out := slices.Clone(marks)
	for i := range out {
		out[i].What = out[i].Text()
	}
	return out
}
