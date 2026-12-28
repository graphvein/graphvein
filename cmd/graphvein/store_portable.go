package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/graphvein/graphvein/internal/indexrun"
	"github.com/graphvein/graphvein/internal/portable"
	"github.com/graphvein/graphvein/internal/storeloc"
)

const storePortableUsage = "usage: graphvein store portable [on|off] [--yes]"

// storePortable is graphvein store portable [on|off] (ADR 0093 revision
// 1): without an argument it says whether this copy is portable; on and
// off show what the switch moves and keeps, ask, and switch.
func storePortable(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("store portable", flag.ContinueOnError)
	flags.SetOutput(stderr)
	yes := flags.Bool("yes", false, "switch without asking")
	var positional []string
	for len(args) > 0 {
		if err := flags.Parse(args); err != nil {
			return 2
		}
		args = flags.Args()
		if len(args) > 0 {
			positional = append(positional, args[0])
			args = args[1:]
		}
	}
	if len(positional) > 1 || (len(positional) == 1 && positional[0] != "on" && positional[0] != "off") {
		fmt.Fprintln(stderr, storePortableUsage)
		return 2
	}
	st, err := portable.Detect()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if len(positional) == 0 {
		if st.On {
			fmt.Fprintf(stdout, "Portable: settings and new indexes are kept beside the program, in %s.\n", st.Dir)
			fmt.Fprintln(stdout, "To go back to the per-user folders: graphvein store portable off")
		} else {
			fmt.Fprintln(stdout, "Not portable: settings and new indexes are kept in the per-user folders.")
			fmt.Fprintf(stdout, "To keep them beside the program, in %s: graphvein store portable on\n", st.Dir)
		}
		return 0
	}
	on := positional[0] == "on"
	r, err := storeResolver()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	plan, err := r.PlanPortable(on)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	printPortablePlan(stdout, plan)
	if !*yes {
		fmt.Fprint(stdout, "Switch? [y/N] ")
		answer, _ := bufio.NewReader(stdin).ReadString('\n')
		answer = strings.ToLower(strings.TrimSpace(answer))
		if answer != "y" && answer != "yes" {
			fmt.Fprintln(stdout, "Nothing was changed.")
			return 1
		}
	}
	res, err := r.SwitchPortable(context.Background(), plan, storeloc.MoveOptions{Wait: indexrun.LockWait})
	if err != nil {
		fmt.Fprintln(stderr, err)
		if errors.Is(err, storeloc.ErrLocked) {
			return 1
		}
		fmt.Fprintln(stderr, "Nothing was changed.")
		return 1
	}
	if on {
		fmt.Fprintf(stdout, "Portable: settings and new indexes are now kept in %s.\n", plan.ToDir)
	} else {
		fmt.Fprintf(stdout, "Not portable: settings and new indexes are now kept in the per-user folders; %s was removed.\n", plan.FromDir)
	}
	if len(res.Remaining) > 0 {
		fmt.Fprintf(stderr, "These old files could not be deleted; delete them by hand: %s\n", strings.Join(res.Remaining, ", "))
		return 1
	}
	return 0
}

// printPortablePlan prints the preview of a switch, as the Settings
// dialog shows it.
func printPortablePlan(w io.Writer, p storeloc.PortablePlan) {
	if p.On {
		fmt.Fprintln(w, "Make this copy portable")
	} else {
		fmt.Fprintln(w, "Stop using portable mode")
	}
	fmt.Fprintf(w, "  from %s\n  to   %s\n", p.FromDir, p.ToDir)
	fmt.Fprintf(w, "  moved:  settings, workspace list (%s) and stores.yaml\n", plural(p.Entries, "folder"))
	fmt.Fprintf(w, "  moved:  %s in the default folder (%s)\n", plural(len(p.Moves), "index"), formatSize(p.Bytes))
	if n := len(p.Pages); n > 0 {
		fmt.Fprintf(w, "  moved:  %s of repositories that hold their own index\n", plural(n, "overview page"))
	}
	for _, s := range p.Stays {
		fmt.Fprintf(w, "  stays:  the index of %s in a folder you chose (%s)\n", s.Folder, s.Dir())
	}
	if p.On && p.Relative > 0 {
		fmt.Fprintf(w, "  stored relative to the data folder: %s on its drive\n", plural(p.Relative, "folder"))
	}
	if p.Free >= 0 {
		fmt.Fprintf(w, "  free:   %s where the indexes go; %s needed\n", formatSize(p.Free), formatSize(p.Bytes))
	}
	fmt.Fprintln(w, "Graphvein copies each index, checks it opens, and only then removes the old copy; if a step fails, nothing is removed.")
	fmt.Fprintln(w, "Close other Graphvein windows and commands first. Settings kept by the browser (Appearance) do not move.")
}

// plural is "1 folder" or "3 folders" ("index" becomes "indexes").
func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	if strings.HasSuffix(word, "x") {
		return fmt.Sprintf("%d %ses", n, word)
	}
	return fmt.Sprintf("%d %ss", n, word)
}
