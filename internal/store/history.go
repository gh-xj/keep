package store

import (
	"fmt"
	"path/filepath"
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
	OnlyPointed bool      `json:"only_pointers,omitempty"`
	Pointers    int       `json:"pointers,omitempty"` // files that are only pointed at
	Run         *Run      `json:"run,omitempty"`
	FailedRun   string    `json:"failed_command,omitempty"` // how the command failed whose refused output was handed over
	NotALogin   []Waiver  `json:"not_a_login,omitempty"`
	MayHold     []string  `json:"may_hold_login,omitempty"` // fields that are named like a login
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
	for _, a := range all {
		out = append(out, Came{Source: s.Name, Arrival: a.Arrival, Put: a.Put.In(s.Loc), Taken: a.Taken.In(s.Loc), By: a.By, Covers: a.Covers,
			Handed: a.Handed, Kept: a.Kept, NewVersions: a.Versions, Failed: len(a.Failed), Partial: a.Partial, Marked: a.Doubts,
			Explained: s.explains(a.Arrival), Void: a.void, Nothing: a.Handed == 0 && len(a.Failed) == 0 && a.Pointers == nil, OnlyPointed: a.Pointers != nil, Run: a.Run, NotALogin: a.NotALogin, MayHold: a.MayHold})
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
		if a.Pointers != nil {
			out[i].Pointers = len(a.Pointers.Files)
		}
	}
	if len(bad) > 0 {
		err = fmt.Errorf("something in %s cannot be listed; run keep check %s", filepath.Join(s.Folder, "arrivals"), s.Name)
	}
	return out, err
}
