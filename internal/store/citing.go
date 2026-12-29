package store

import (
	"errors"
	"io"
	"slices"
	"strings"

	"github.com/gh-xj/keep/internal/citetext"
)

// Asked is an original whose citations are looked for, and what its source says of it.
type Asked struct {
	*citetext.Asked
	Damaged bool     // it is cited by its hash, and cannot be opened any more
	Lost    bool     // some of what that source keeps cannot be read, and its hashes are not looked for
	Also    []string // other names of the same bytes in that source; a citation without a hash may use one
}

// Citing makes the question, or says that there is no such original: a mistake must not read as "nowhere".
func (f *Finder) Citing(r citetext.Ref) (*Asked, error) {
	s, err := f.shelf(r.Source)
	if err != nil && r.Sum == "" {
		return nil, err
	}
	rows := err == nil && s.source.Kind == Rows
	a := &Asked{Asked: citetext.Ask(r, rows, func(x citetext.Ref) bool { return f.Open(x, io.Discard) == nil }, func(x citetext.Ref) bool {
		there, _ := f.called(x)
		return there
	})}
	switch {
	case r.Sum != "":
		if err := f.Open(r, io.Discard); err != nil {
			there, _ := f.called(r)
			if s == nil || errors.As(err, new(ErrMisnamed)) || !rows && s.called(r.Sum) == "" || rows && (s.whole || !there) {
				return nil, unreached(err)
			}
			a.Damaged = true
		}
		a.Want(r.Sum)
	case rows:
		known := false
		for _, o := range objects(s.all) {
			id, one := strings.CutPrefix(r.Name, o+"#")
			if !one && !covers(r.Name, o) {
				continue
			}
			for _, versions := range s.readRows(f.home, o) {
				for _, l := range versions {
					if !one || s.isCalled(l, id) {
						known = true
						a.Want(hash(l))
					}
				}
			}
		}
		if !known {
			return nil, ErrUnreached{s.source.nothing(r.Name)}
		}
	default:
		known := false
		held := func(name, sum string) {
			if covers(r.Name, name) && len(sum) == 64 {
				known = true
				a.Want(sum)
			}
		}
		for _, x := range s.all {
			for _, m := range x.Set {
				held(m.Path, m.SHA256)
			}
			if x.Run != nil && x.Run.Script != nil {
				held(x.Run.Script.Path, x.Run.Script.SHA256)
			}
		}
		if !known {
			return nil, ErrUnreached{s.source.nothing(r.Name)}
		}
	}
	a.Lost = r.Sum == "" && !s.whole
	var came []citetext.Came
	if s != nil && !rows && !strings.HasSuffix(r.Name, "/") {
		for _, x := range s.all {
			for _, m := range x.Set {
				if other := citetext.CleanName(m.Path); m.Bytes > 0 && a.Wanted(m.SHA256) && other != citetext.CleanName(r.Name) && !slices.Contains(a.Also, "keep:"+r.Source+"/"+other) {
					a.Also = append(a.Also, "keep:"+r.Source+"/"+other)
				}
				from := m.Notes["from"]
				if from == "" {
					from = x.Notes["from"]
				}
				came = append(came, citetext.Came{Name: citetext.CleanName(m.Path), From: from, Sum: m.SHA256})
			}
		}
	}
	if s != nil {
		a.Traces(s.source.Name, came)
	}
	return a, a.Compile()
}

// covers says that a question for this name, folder or object means that one too.
func covers(asked, name string) bool {
	asked, name = citetext.CleanName(asked), citetext.CleanName(name)
	return name == asked || strings.HasSuffix(asked, "/") && strings.HasPrefix(name, asked)
}
