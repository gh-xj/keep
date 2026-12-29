package cli

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// printed gives the commands in an answer, each as it stands after the words that say what it is for.
func printed(said string) (lines []string) {
	for _, l := range strings.Split(said, "\n") {
		for _, begins := range []string{"git -C ", "jq -j ", "chmod "} {
			if at := strings.Index(l, ": "+begins); at >= 0 {
				lines = append(lines, l[at+2:])
			}
		}
	}
	return lines
}

// The rules of a project are written by hand, and its newest lines stand nowhere else: no commit and no arrival has them. When the
// file had a slip in it, or could not be read, declare --here gave the lines that bring an older text back, and each of them writes
// over the file. Every command that is printed is run here as it stands, and what the owner had has to be there after it.
func TestNoLineForADeclarationThatIsThereWritesOverIt(t *testing.T) { // INV-14
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("no jq")
	}
	const file = "house/.keep/config.yaml"
	holds := func(w *world, want string) func() error {
		return func() error {
			if now, err := os.ReadFile(w.p(file)); err != nil || string(now) != want {
				return fmt.Errorf("the file has (%v):\n%s\nand had:\n%s", err, now, want)
			}
			return nil
		}
	}
	for _, git := range []bool{true, false} {
		for name, c := range map[string]struct {
			make  func(w *world, rules string) (still func() error) // what is wrong with the file, and how to see that nothing of the owner is lost
			why   string
			do    string                       // the one thing to do, in which FILE is the file and FOLDER its folder
			lines int                          // how many commands that is
			mend  func(w *world, rules string) // doing it, where it is no command
			back  bool                         // after that the file is gone, and the lines that bring a text back are the right ones
		}{
			"a slip in the newest line": {
				func(w *world, rules string) func() error {
					slip := strings.Replace(rules, "why: held the wrong page", "why: held the wrong page, colour: red", 1)
					w.write(file, slip)
					return holds(w, slip)
				},
				"field colour not found", "correct FILE by hand", 0,
				func(w *world, rules string) { w.write(file, rules) }, false,
			},
			"only comments": {
				func(w *world, rules string) func() error {
					off := "# " + strings.ReplaceAll(rules, "\n", "\n# ") + "\n"
					w.write(file, off)
					return holds(w, off)
				},
				"config.yaml has nothing in it", "correct FILE by hand", 0,
				func(w *world, rules string) { w.write(file, rules) }, false,
			},
			"it may not be read": {
				func(w *world, rules string) func() error {
					if err := os.Chmod(w.p(file), 0); err != nil {
						w.Fatal(err)
					}
					return holds(w, rules)
				},
				"permission denied", "make it readable, and run this again: chmod u+r FILE", 1, nil, false,
			},
			"its folder lets nobody in": {
				func(w *world, rules string) func() error {
					if err := os.Chmod(w.p("house/.keep"), 0); err != nil {
						w.Fatal(err)
					}
					w.Cleanup(func() { _ = os.Chmod(w.p("house/.keep"), 0o700) })
					return holds(w, rules)
				},
				"permission denied", "let yourself into its folder, and run this again: chmod u+rx FOLDER", 1, nil, false,
			},
			"a folder in its place": {
				func(w *world, rules string) func() error {
					w.remove(file)
					w.write(file+"/mine.txt", "mine\n")
					return func() error {
						_, err := os.Stat(w.p(file + "/mine.txt"))
						return err
					}
				},
				"is a directory", "a file belongs there, and it is a folder: move FILE out of the way, and run this again", 0,
				func(w *world, rules string) {
					if err := os.Rename(w.p(file), w.p("moved-away")); err != nil {
						w.Fatal(err)
					}
				}, true,
			},
			"a link to nowhere": {
				func(w *world, rules string) func() error {
					w.remove(file)
					if err := os.Symlink(w.p("nowhere/config.yaml"), w.p(file)); err != nil {
						w.Fatal(err)
					}
					return func() error {
						_, err := os.Readlink(w.p(file))
						return err
					}
				},
				"its config.yaml is a link to ", "put back what the link led to, or take the link FILE away, and run this again", 0,
				func(w *world, rules string) { w.remove(file) }, true,
			},
		} {
			t.Run(name+map[bool]string{true: " in git", false: " not in git"}[git], func(t *testing.T) { // no comma: the folder of the test is in a rule
				if os.Geteuid() == 0 && c.lines > 0 {
					t.Skip("whoever runs this may read every file")
				}
				w := newWorld(t)
				w.write("house/a/x", "x\n")
				w.write("disk/x", "")
				if git {
					w.git(w.p("house"), "init", "-q", "-b", "main")
				}
				w.Chdir(w.p("house"))
				w.keep(0, "declare", "house", "--here", "--what", "what the house rests on", "--who", "me")
				w.keep(0, "put", w.write("in/page.txt", "a page\n"), "--under", "house:W-1")
				if git {
					w.git(w.p("house"), "add", ".")
					w.git(w.p("house"), "commit", "-qm", "first")
				}
				recorded, err := os.ReadFile(w.p(file))
				if err != nil {
					t.Fatal(err)
				}
				// the owner writes three rules by hand
				rules := string(recorded) + "was: [work/plot, work/lab]\nlarge: {over: 50MB, at: " + w.p("disk") + "}\nvoid:\n  - {arrival: " + w.arrivalOf("", 1) + ", why: held the wrong page}\n"
				w.write(file, rules)
				w.keep(0, "check", "house")
				still := c.make(w, rules)

				out, hints := w.keep(4, "check", "house")
				_, said := w.keep(1, "declare", "--here")
				w.has(said, c.why)
				lines := append(printed(out+hints), printed(said)...)
				for _, line := range lines {
					if out, err := exec.Command("sh", "-c", line).CombinedOutput(); err != nil {
						t.Fatalf("%s: %v: %s", line, err, out)
					}
				}
				if err := still(); err != nil {
					t.Fatalf("after the commands that were printed, %s:\n%v", lines, err)
				}
				w.has(said, "Nothing was changed. What to do: "+strings.NewReplacer("FILE", w.p(file), "FOLDER", w.p("house/.keep")).Replace(c.do)+"\n")
				if len(lines) != c.lines {
					t.Fatalf("%d commands, and %d are expected:\n%s", len(lines), c.lines, said)
				}
				if c.mend != nil {
					c.mend(w, rules)
				}
				if c.back { // nothing is there to write over now
					_, said = w.keep(1, "declare", "--here")
					w.has(said, "but its config.yaml is gone. Nothing was changed. What to do")
					lines = printed(said)
					if len(lines) == 0 {
						t.Fatalf("no line that brings a text back:\n%s", said)
					}
					if out, err := exec.Command("sh", "-c", lines[0]).CombinedOutput(); err != nil {
						t.Fatalf("%s: %v: %s", lines[0], err, out)
					}
					rules = string(recorded) // as the line says: what was written after that is not in it
				}
				if err := holds(w, rules)(); err != nil {
					t.Fatal(err)
				}
				out, _ = w.keep(0, "declare", "--here")
				w.has(out, "is on the list of this computer")
				w.keep(0, "check", "house")
			})
		}
	}
}

// Rules that were written by hand and added to git, and are in no commit yet, stand in the index of git and nowhere else. Then the
// file is lost or emptied. The line for git brought the text of the last commit back and wrote it over the index too, and keep
// said that all was well; the text of a record, taken instead, went over the index by the line to commit that came after it. Every
// command that is printed is run here as it stands: the rules are in the file again, and git still has them.
func TestALineThatBringsRulesBackLeavesWhatWasAddedToGit(t *testing.T) { // INV-14
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("no jq")
	}
	const file = "house/.keep/config.yaml"
	house := func(t *testing.T, commit bool) (w *world, recorded string) {
		w = newWorld(t)
		w.write("house/a/x", "x\n")
		w.write("disk/x", "")
		w.git(w.p("house"), "init", "-q", "-b", "main")
		w.Chdir(w.p("house"))
		w.keep(0, "declare", "house", "--here", "--what", "what the house rests on", "--who", "me")
		w.keep(0, "put", w.write("in/page.txt", "a page\n"), "--under", "house:W-1")
		if commit {
			w.git(w.p("house"), "add", ".")
			w.git(w.p("house"), "commit", "-qm", "first")
		}
		b, err := os.ReadFile(w.p(file))
		if err != nil {
			t.Fatal(err)
		}
		return w, string(b)
	}
	holds := func(w *world, want string) {
		w.Helper()
		if now, err := os.ReadFile(w.p(file)); err != nil || string(now) != want {
			w.Fatalf("the file has (%v):\n%s\nand the rules were:\n%s", err, now, want)
		}
	}
	inGit := func(w *world, want string) {
		w.Helper()
		if has := w.gitSays(w.p("house"), "show", ":.keep/config.yaml"); has != want {
			w.Fatalf("git has:\n%s\nand the rules that were added to it were:\n%s", has, want)
		}
	}
	run := func(w *world, line string) {
		w.Helper()
		if out, err := exec.Command("sh", "-c", line).CombinedOutput(); err != nil {
			w.Fatalf("%s: %v: %s", line, err, out)
		}
	}
	for name, lose := range map[string]func(w *world){
		"gone":  func(w *world) { w.remove(file) },
		"empty": func(w *world) { w.write(file, "") },
		"blank": func(w *world) { w.write(file, "\n  \n") },
	} {
		for _, commit := range []bool{true, false} {
			t.Run(name+map[bool]string{true: " after a commit", false: " before the first commit"}[commit], func(t *testing.T) {
				w, recorded := house(t, commit)
				rules := recorded + "was: [work/plot, work/lab]\nlarge: {over: 50MB, at: " + w.p("disk") + "}\nvoid:\n  - {arrival: " + w.arrivalOf("", 1) + ", why: held the wrong page}\n"
				w.write(file, rules)
				w.keep(0, "check", "house")
				w.git(w.p("house"), "add", ".keep") // and the commit is to come later
				lose(w)

				out, hints := w.keep(4, "check", "house")
				_, said := w.keep(1, "declare", "--here")
				lines := append(printed(out+hints), printed(said)...)
				from := "git -C " + w.real("house") + " checkout -- .keep/config.yaml"
				if len(lines) != 2 || lines[0] != from || lines[1] != from { // the text of the record is the older one
					t.Fatalf("check and declare --here should each give the line %s, and no other:\n%s%s%s", from, out, hints, said)
				}
				w.has(said, "What to do: to have config.yaml as it was added to git, which no commit has yet (last changed on ")
				for _, line := range lines {
					run(w, line)
					holds(w, rules)
					inGit(w, rules)
				}
				out, said = w.keep(0, "declare", "--here")
				w.has(out, "is on the list of this computer")
				w.commit(out + said) // the line to commit, as it is printed after that
				inGit(w, rules)
				holds(w, rules)
				w.keep(0, "check", "house")
			})
		}
	}

	// The text of a record is given too where it is the newer one, and then first: here the owner wrote one more rule after
	// git add, and an arrival wrote the file down as it was then. Neither line takes anything from git.
	t.Run("an arrival saw a newer text", func(t *testing.T) {
		w, recorded := house(t, true)
		added := recorded + "was: [work/plot, work/lab]\n"
		w.write(file, added)
		w.git(w.p("house"), "add", ".keep")
		newer := added + "void:\n  - {arrival: " + w.arrivalOf("", 1) + ", why: held the wrong page}\n"
		w.write(file, newer)
		w.clock("2099-01-01T20:00:00Z") // the clock of git and of the files is the real one
		w.keep(0, "put", w.write("in/page2.txt", "another page\n"), "--under", "house:W-1")
		w.remove(file)
		out, hints := w.keep(4, "check", "house")
		lines := printed(out + hints)
		if len(lines) != 2 || !strings.HasPrefix(lines[0], "jq -j .declaration ") || lines[1] != "git -C "+w.real("house")+" checkout -- .keep/config.yaml" {
			t.Fatalf("the text of the record first, then the one that was added to git:\n%s%s", out, hints)
		}
		w.has(out+hints, "house: or, only if that does not work, to have config.yaml as it was added to git, which no commit has yet (last changed on ")
		run(w, lines[0])
		holds(w, newer)
		inGit(w, added)
		w.remove(file)
		run(w, lines[1])
		holds(w, added)
		inGit(w, added)
	})

	// What git add took is that the file is gone, or nothing of it yet (git add -N): then the index has no text that could be lost,
	// and the lines are as they were.
	t.Run("nothing of it was added", func(t *testing.T) {
		w, recorded := house(t, true)
		w.remove(file)
		w.git(w.p("house"), "add", "-A", ".keep")
		_, said := w.keep(1, "declare", "--here")
		lines := printed(said)
		if len(lines) == 0 || lines[0] != "git -C "+w.real("house")+" checkout HEAD -- .keep/config.yaml" {
			t.Fatalf("the text of the last commit should come first:\n%s", said)
		}
		run(w, lines[0])
		holds(w, recorded)

		w, recorded = house(t, false)
		w.git(w.p("house"), "add", "-N", ".keep/config.yaml")
		w.write(file, "")
		_, said = w.keep(1, "declare", "--here")
		lines = printed(said)
		if len(lines) != 1 || !strings.HasPrefix(lines[0], "jq -j .declaration ") {
			t.Fatalf("only a record has its text:\n%s", said)
		}
		run(w, lines[0])
		holds(w, recorded)
	})
}

// For a rules file with nothing in it that neither git nor a record has, declare --here says to write it by hand, with the name.
// That is the name which the list of this computer has for the folder, not what the folder is called: by the other one the
// project was a second one, and keep refused it. A folder that is called as no source can be gives no name.
func TestTheNameToWriteIsTheOneOnTheList(t *testing.T) { // INV-14
	w := newWorld(t)
	w.write("house-repo/x", "")
	w.Chdir(w.p("house-repo"))
	w.keep(0, "declare", "house", "--here", "--what", "what it rests on", "--who", "me")
	w.write("house-repo/.keep/config.yaml", "")
	for _, args := range [][]string{{"declare", "--here"}, {"declare", "house", "--here", "--what", "x", "--who", "me"}} {
		_, said := w.keep(1, args...)
		w.has(said, "write it by hand, with name, what and who as they were: name: house\n")
	}
	w.write("house-repo/.keep/config.yaml", "name: house\nwhat: what it rests on\nwho: me\n") // what it says
	w.keep(0, "check", "house")
	out, _ := w.keep(0, "declare", "--here")
	w.has(out, "house: "+w.p("house-repo/.keep")+" is on the list of this computer")

	w.write("My Folder/.keep/config.yaml", "")
	w.Chdir(w.p("My Folder"))
	_, said := w.keep(1, "declare", "--here")
	w.has(said, "write it by hand, with name, what and who as they were\n")
	w.hasNot(said, "name: My Folder")
}

// The rules of a project carry another name than the list of this computer has for its folder, as after a new name came in through
// git. check could not read it, exit 4, while declare NAME --here said that it is on the list, with a zone that was not in force,
// and declare --here put the folder on the list a second time. Now both say what to do, and each of the two ways works.
func TestAProjectUnderAnotherNameThanTheListHasIsNotFine(t *testing.T) { // INV-14
	for _, renamed := range []bool{true, false} {
		w := newWorld(t)
		w.write("pj/x", "")
		w.Chdir(w.p("pj"))
		w.keep(0, "declare", "pj", "--here", "--what", "a made-up project", "--who", "me", "--zone", "UTC")
		w.rewrite("pj/.keep/config.yaml", "name: pj\n", "name: other\n")
		list, err := os.ReadFile(w.p("cfg/sources.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		file := w.p("pj/.keep/config.yaml")
		do := "if the project is called other now, write other: in the place of pj: in " + w.p("cfg/sources.yaml") + ", then: cd " + w.p("pj") + " && keep declare --here; if it is not, correct the name in " + file + " by hand"

		out, hints := w.keep(4, "check", "pj")
		w.has(out+hints, `pj: config.yaml says its name is "other"`)
		w.has(out+hints, do)
		_, said := w.keep(4, "put", w.write("in/a.txt", "a\n"), "--under", "pj:W-1")
		w.has(said, `config.yaml says its name is "other". What to do: keep check pj`)
		for _, args := range [][]string{{"declare", "pj", "--here", "--what", "a made-up project", "--who", "me"}, {"declare", "pj", "--here", "--what", "x", "--who", "me", "--zone", "Asia/Tokyo"},
			{"declare", "pj", "--here"}, {"declare", "--here"}, {"declare", "other", "--here", "--what", "x", "--who", "me"}} {
			out, said := w.keep(1, args...)
			w.has(said, file+` says its name is "other", and the list of this computer has that folder as pj. Nothing was changed. What to do: `+do+"\n")
			w.hasNot(out+said, "counted in")
			w.hasNot(said, "is missing")
			if now, _ := os.ReadFile(w.p("cfg/sources.yaml")); string(now) != string(list) {
				t.Fatalf("%s: the list is now\n%s", args, now)
			}
		}
		name := "pj"
		if renamed { // the one way: the line of the list gets the new name
			name = "other"
			w.rewrite("cfg/sources.yaml", "pj:", "other:")
			w.Chdir(w.p("pj"))
			out, _ := w.keep(0, "declare", "--here")
			w.has(out, "other: "+w.p("pj/.keep")+" is on the list of this computer; days and months are counted in UTC")
		} else { // the other: the name is put right by hand
			w.rewrite("pj/.keep/config.yaml", "name: other\n", "name: pj\n")
			out, _ := w.keep(0, "declare", "pj", "--here")
			w.has(out, "pj: "+w.p("pj/.keep")+" is on the list of this computer; days and months are counted in UTC")
		}
		w.keep(0, "check")
		w.keep(0, "put", w.p("in/a.txt"), "--under", name+":W-1")
	}
}

// follow does what the line for a project under a new name says, as it says it: the new name in the place of the old one in the
// list, and in the file that says whose large files a folder has, where the line names that.
func (w *world) follow(said, old, name string) {
	w.Helper()
	w.has(said, "if the project is called "+name+" now, write "+name+": in the place of "+old+": in "+w.p("cfg/sources.yaml"))
	w.rewrite("cfg/sources.yaml", old+":", name+":")
	if _, rest, found := strings.Cut(said, ", and "+name+" in the place of "+old+" in "); found {
		owner, _, _ := strings.Cut(rest, ", which says whose large files are there")
		if b, err := os.ReadFile(owner); err != nil || string(b) != old+"\n" {
			w.Fatalf("%s should have the old name (%v): %q", owner, err, b)
		}
		if err := os.WriteFile(owner, []byte(name+"\n"), 0o600); err != nil {
			w.Fatal(err)
		}
	}
	w.has(said, ", then: cd "+w.p("pj")+" && keep declare --here; if it is not, correct the name in "+w.p("pj/.keep/config.yaml")+" by hand")
}

// The line for a project under a new name, done as it says, loses nothing of what the line of the list holds: where this computer
// has the large files of the project, or that it has none of them. Before, it said to take the line out, and declare --here wrote
// a plain one: check then missed the files, latest failed, and the next large file went to where the rules say. The folder of the
// large files names its project too, in the file source. The line says so where that file has the old name; where nobody could
// read it then, as on a disk that was off, the put that is refused there says what to write, and not to take another folder.
func TestANewNameKeepsWhereTheLargeFilesAre(t *testing.T) { // INV-14, INV-39
	for name, c := range map[string]struct {
		list string // the line of the list, "" for the one that declare wrote
		in   string // where the large files are on this computer, "" for nowhere
		off  bool   // that folder is not there while the name changes
	}{
		"the list says where":                 {"pj: {folder: FOLDER, large: MINE}\n", "mine", false},
		"the list says none are here":         {"pj: {folder: FOLDER, large: none}\n", "", false},
		"only the rules say where":            {"", "default", false},
		"the list says where and that is off": {"pj: {folder: FOLDER, large: MINE}\n", "mine", true},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			for _, folder := range []string{"mine", "default", "pj"} {
				w.write(folder+"/x", "")
			}
			w.Chdir(w.p("pj"))
			w.keep(0, "declare", "pj", "--here", "--what", "a made-up project", "--who", "me", "--zone", "UTC")
			rules, err := os.ReadFile(w.p("pj/.keep/config.yaml"))
			if err != nil {
				t.Fatal(err)
			}
			w.write("pj/.keep/config.yaml", string(rules)+"large: {over: 1MB, at: "+w.p("default")+"}\n")
			a, b := w.big("a.mov", "aaaaaaaaab"), w.big("b.mov", "bbbbbbbbbc")
			list := strings.NewReplacer("FOLDER", w.p("pj/.keep"), "MINE", w.p("mine")).Replace(c.list)
			if c.in == "" { // another computer stored it, and has it
				w.keep(0, "put", a, "--under", "pj:W-1")
				w.remove("default/arrivals")
				w.write("cfg/sources.yaml", list)
			} else {
				if list != "" {
					w.write("cfg/sources.yaml", list)
				}
				w.keep(0, "put", a, "--under", "pj:W-1")
				there(t, true, w.p(c.in+"/arrivals/"+w.arrivalOf("", 1)+"/files/W-1/a.mov"))
			}
			w.keep(0, "check", "pj")
			before, err := os.ReadFile(w.p("cfg/sources.yaml"))
			if err != nil {
				t.Fatal(err)
			}

			w.rewrite("pj/.keep/config.yaml", "name: pj\n", "name: other\n") // as it comes in through git
			if c.off {
				if err := os.Rename(w.p("mine"), w.p("mine-off")); err != nil {
					t.Fatal(err)
				}
			}
			_, said := w.keep(1, "declare", "--here")
			out, hints := w.keep(4, "check", "pj")
			_, do, _ := strings.Cut(said, "What to do: ")
			w.has(out+hints, "pj: "+do)
			w.hasNot(said, "take the line")
			if named := strings.Contains(said, "which says whose large files are there"); named != (c.in != "" && !c.off) {
				t.Fatalf("it names the file that says whose large files a folder has: %v\n%s", named, said)
			}
			w.follow(said, "pj", "other")
			out, _ = w.keep(0, "declare", "--here")
			w.has(out, "other: "+w.p("pj/.keep")+" is on the list of this computer")
			if now, _ := os.ReadFile(w.p("cfg/sources.yaml")); string(now) != strings.Replace(string(before), "pj:", "other:", 1) {
				t.Fatalf("the list was\n%s\nand is\n%s", before, now)
			}
			if c.off {
				if err := os.Rename(w.p("mine-off"), w.p("mine")); err != nil {
					t.Fatal(err)
				}
			}

			out, _ = w.keep(0, "check", "other")
			if c.in == "" { // as before the new name
				w.has(out, "other: not read: 1 files (on a disk of another computer); the rest is ok")
				_, said = w.keep(1, "put", b, "--under", "other:W-1")
				w.has(said, "nothing says where such files go on this computer")
				return
			}
			w.has(out, "other: ok")
			want, _ := os.ReadFile(a)
			if got, _ := w.keep(0, "latest", "other", "W-1/a.mov"); got != string(want) {
				t.Fatalf("%d bytes of a.mov come back, not %d", len(got), len(want))
			}
			if c.off { // nobody could read the file then
				owner := w.p("mine/source")
				w.refused(owner+" says pj, which is what other was called before: write other into that file in its place, and run this again", []string{"mine", "default"}, b, "--under", "other:W-1")
				w.write("mine/source", "other\n")
			}
			w.keep(0, "put", b, "--under", "other:W-1")
			there(t, true, w.p(c.in+"/arrivals/"+w.arrivalOf("", 2)+"/files/W-1/b.mov"))
			if other := map[string]string{"mine": "default", "default": "mine"}[c.in]; len(tree(t, w.p(other))) != 1 {
				t.Fatalf("in the other folder: %v", tree(t, w.p(other)))
			}
			w.keep(0, "check", "other")
		})
	}
}

// A new name that the list of this computer has for another folder is not written into it: the name would be there twice, and
// nothing could read the list. And where the list has the folder by both names, as declare --here of 0.12.0 left it, the line with
// the old name goes, after what it says of the large files is in the other.
func TestANewNameThatTheListHasIsNotWrittenThereTwice(t *testing.T) { // INV-14
	project := func(t *testing.T) (w *world, file string) {
		w = newWorld(t)
		w.write("pj/x", "")
		w.Chdir(w.p("pj"))
		w.keep(0, "declare", "pj", "--here", "--what", "a made-up project", "--who", "me", "--zone", "UTC")
		w.keep(0, "put", w.write("in/a.txt", "a\n"), "--under", "pj:W-1")
		return w, w.p("pj/.keep/config.yaml")
	}
	t.Run("another project has it", func(t *testing.T) {
		w, file := project(t)
		w.write("elsewhere/x", "")
		w.Chdir(w.p("elsewhere"))
		w.keep(0, "declare", "other", "--here", "--what", "another made-up project", "--who", "me", "--zone", "UTC")
		w.Chdir(w.p("pj"))
		w.rewrite("pj/.keep/config.yaml", "name: pj\n", "name: other\n")
		list, _ := os.ReadFile(w.p("cfg/sources.yaml"))
		do := "the list of this computer has a source called other already, in " + w.p("elsewhere/.keep") + ", and two cannot have one name: give one of them another name; for this one, correct the name in " + file + " by hand"
		_, said := w.keep(1, "declare", "--here")
		w.has(said, "Nothing was changed. What to do: "+do+"\n")
		w.hasNot(said, "in the place of")
		out, hints := w.keep(4, "check")
		w.has(out+hints, "pj: "+do+"\n")
		if now, _ := os.ReadFile(w.p("cfg/sources.yaml")); string(now) != string(list) {
			t.Fatalf("the list is now\n%s", now)
		}
		w.rewrite("pj/.keep/config.yaml", "name: other\n", "name: third\n") // what it says: another name for this one
		_, said = w.keep(1, "declare", "--here")
		w.follow(said, "pj", "third")
		w.keep(0, "declare", "--here")
		w.keep(0, "check")
		w.keep(0, "put", w.p("in/a.txt"), "--under", "third:W-2")
	})
	for name, large := range map[string]bool{"the folder is there by both names": false, "and the old line says where the large files are": true} {
		t.Run(name, func(t *testing.T) {
			w, file := project(t)
			w.write("mine/x", "")
			w.write("default/x", "")
			old, do := "pj: "+w.p("pj/.keep")+"\n", "take the line pj: out of "+w.p("cfg/sources.yaml")+", which has the folder as other too"
			if large {
				old = "pj: {folder: " + w.p("pj/.keep") + ", large: " + w.p("mine") + "}\n"
				do = "write large: " + w.p("mine") + " into the line other: of " + w.p("cfg/sources.yaml") + ", as the line pj: has it, and take that one out" +
					", and other in the place of pj in " + w.p("mine/source") + ", which says whose large files are there"
				w.rewrite("pj/.keep/config.yaml", "name: pj\n", "name: pj\nlarge: {over: 1MB, at: "+w.p("default")+"}\n")
				w.write("cfg/sources.yaml", old)
				w.keep(0, "put", w.big("a.mov", "aaaaaaaaab"), "--under", "pj:W-1")
			}
			w.rewrite("pj/.keep/config.yaml", "name: pj\n", "name: other\n")
			w.write("cfg/sources.yaml", "other: "+w.p("pj/.keep")+"\n"+old)
			out, hints := w.keep(4, "check")
			w.has(out+hints, "pj: if the project is called other now, "+do+", then: cd "+w.p("pj")+" && keep declare --here; if it is not, correct the name in "+file+" by hand\n")
			w.hasNot(out+hints, "write other: in the place of")
			w.write("cfg/sources.yaml", strings.Replace(old, "pj:", "other:", 1)) // what it says
			if large {
				w.write("mine/source", "other\n")
			}
			w.keep(0, "declare", "--here")
			w.keep(0, "check")
			w.keep(0, "put", w.p("in/a.txt"), "--under", "other:W-2")
			if large {
				w.keep(0, "put", w.big("b.mov", "bbbbbbbbbc"), "--under", "other:W-2")
				there(t, true, w.p("mine/arrivals/"+w.arrivalOf("", 4)+"/files/W-2/b.mov"))
				w.keep(0, "check")
			}
		})
	}
}
