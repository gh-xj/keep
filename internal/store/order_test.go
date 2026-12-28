package store

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
	"time"
)

// order reads lines such as {4170000001, day, after...} and gives the numbers in their order; day 0 is a record without a time.
func order(void int, lines ...[]int) string {
	all := []*arrival{}
	for _, l := range lines {
		a := &arrival{raw: []byte{'{'}, void: l[0] == void}
		a.Arrival, a.After = l[0], l[2:]
		if l[1] != 0 {
			a.Put = time.Date(2026, 1, l[1], 0, 0, 0, 0, time.UTC)
		}
		all = append(all, a)
	}
	rand.Shuffle(len(all), func(i, j int) { all[i], all[j] = all[j], all[i] })
	byTime(all)
	out := []int{}
	for _, a := range all {
		out = append(out, a.Arrival/perComputer*10+a.Arrival%perComputer)
	}
	return fmt.Sprint(out)
}

func TestOrderBetweenComputers(t *testing.T) { // INV-34
	const a, b, c = 2000000000, 3000000000, 4000000000
	for _, x := range []struct {
		name, want string
		void       int
		lines      [][]int
	}{
		{"by the clock", "[20001 30001 20002]", 0, [][]int{{a + 1, 1}, {b + 1, 2}, {a + 2, 3}}},
		{"then by the number", "[20001 30001]", 0, [][]int{{b + 1, 1}, {a + 1, 1}}},
		{"seen goes before the clock", "[20001 30001]", 0, [][]int{{a + 1, 300}, {b + 1, 2, a + 1}}},
		{"also over a third", "[20001 30001 40001]", 0, [][]int{{a + 1, 300}, {b + 1, 200, a + 1}, {c + 1, 2, b + 1}}},
		{"ahead, and a third saw nothing", "[20001 30001 40001]", 0, [][]int{{a + 1, 300}, {b + 1, 2, a + 1}, {c + 1, 3}}},
		{"ahead, and nobody saw it", "[20001 20002 30001]", 0, [][]int{{a + 1, 300}, {a + 2, 2}, {b + 1, 3}}},
		{"a void clock behind", "[30001 20001 20002]", a + 2, [][]int{{a + 1, 5}, {a + 2, 1}, {b + 1, 4}}},
		{"a record without a time", "[30001 20001 20002]", 0, [][]int{{a + 1, 5}, {a + 2, 0}, {b + 1, 4}}},
		{"what it saw is gone", "[20001 30001 20003]", 0, [][]int{{a + 1, 5}, {b + 1, 4, a + 2}, {a + 3, 6}}},
		{"a circle", "[20001 20002 30001]", 0, [][]int{{a + 1, 1, b + 1}, {a + 2, 2}, {b + 1, 3, a + 2}}},
		{"nonsense", "[20001 20002]", 0, [][]int{{a + 1, 1, a + 2, a + 1, -5, 0, 1 << 60}, {a + 2, 2, 7}}},
	} {
		for range 5 {
			if got := order(x.void, x.lines...); got != x.want {
				t.Errorf("%s: %s, not %s", x.name, got, x.want)
			}
		}
	}
}

func TestOrderOfMany(t *testing.T) { // INV-34
	all, own, last := []*arrival{}, map[int]int{}, map[int]int{}
	for i := range 5000 {
		c := 2000 + rand.IntN(5)
		own[c]++
		a := &arrival{raw: []byte{'{'}}
		a.Arrival, a.Put = c*perComputer+own[c], time.Unix(int64(i+rand.IntN(3000)), 0)
		for o, n := range last {
			if o != c && rand.IntN(2) == 0 {
				a.After = append(a.After, n)
			}
		}
		last[c] = a.Arrival
		all = append(all, a)
	}
	began := time.Now()
	byTime(all)
	if d := time.Since(began); d > time.Second {
		t.Error(d)
	}
	t.Log(time.Since(began))
	done := map[int]int{}
	for _, a := range all {
		if c := a.Arrival / perComputer; done[c] != a.Arrival%perComputer-1 {
			t.Fatal("not as counted")
		} else {
			done[c]++
		}
		if slices.ContainsFunc(a.After, func(n int) bool { return done[n/perComputer] < n%perComputer }) {
			t.Fatal("before something it had seen")
		}
	}
}
