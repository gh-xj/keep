package cli

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/gh-xj/keep/internal/store"
)

// arrivals is ls of one source, arrival by arrival.
func (c *lsCmd) arrivals(g *cli) error {
	if len(c.Sources) != 1 {
		return store.ErrUsage{Text: "--arrivals is of one source: keep ls SOURCE --arrivals"}
	}
	came, err := g.home.Arrivals(c.Sources[0])
	t := table{{"ARRIVAL", "PUT", "BY", "HANDED", "NEW", "ABOUT IT"}}
	for _, a := range came {
		if c.JSON {
			err = errors.Join(err, g.json(a))
			continue
		}
		var about []string
		add := func(is bool, s string) {
			if is {
				about = append(about, s)
			}
		}
		add(a.Void, "void")
		add(a.Nothing, "nothing there")
		add(a.OnlyPointed, fmt.Sprintf("not kept, only pointed at: %d files", a.Pointers))
		add(a.Covers != "", "covers "+a.Covers)
		add(!a.Taken.Equal(a.Put), "taken "+a.Taken.Format(store.Printed))
		add(a.Partial && !a.OnlyPointed && !a.Run.Failed(), "partial")
		add(a.Failed > 0, fmt.Sprintf("parts not read: %d", a.Failed))
		for _, d := range a.Marked {
			add(true, fmt.Sprintf("marked: %s: %d", d.What, d.Count))
		}
		add(a.Run != nil && !a.Run.Failed(), "a command's output")
		if a.Run != nil && a.Run.Exit != 0 && !a.Run.Failed() {
			add(true, fmt.Sprintf("exit %d, taken for an answer", a.Run.Exit))
		}
		if a.Run.Failed() {
			add(true, "the command failed: "+a.Run.How())
		}
		if a.FailedRun != "" {
			add(true, "the command failed: "+a.FailedRun)
		}
		for _, x := range a.NotALogin {
			add(true, "let through as no login: "+x.Field)
		}
		add(len(a.MayHold) > 0, "may hold a login: "+strings.Join(a.MayHold, ", "))
		add(a.Explained, "explained")
		t = append(t, []string{strconv.Itoa(a.Arrival), a.Put.Format(store.Printed), a.By, strconv.Itoa(a.Handed), strconv.Itoa(a.Kept), strings.Join(about, "; ")})
	}
	if c.JSON {
		return err
	}
	return errors.Join(t.print(g.out), err)
}
