package entry

import (
	"fmt"
	"math"
	"strconv"
)

// commandLimit is how many commands of one program are listed before a
// command that is listed already, reached by another path, is only counted
// (T155). Groups that share subcommands have one command per path, twice as
// many with every level: without a limit an index run may not finish. A
// program without shared groups is always listed whole. Tests lower it.
var commandLimit = 5000

// commandTree lists the commands of one program. O is a family's command
// object.
type commandTree[O comparable] struct {
	// kids are the children of a command that is only counted.
	kids   func(O) []O
	listed uint64
	// missing counts the commands below shared groups that are not listed;
	// more says there are others the count leaves out (groups that hold
	// each other).
	missing uint64
	more    bool
	// sizes are the commands at and below an object, for those listed whole
	// or counted; seen holds the objects listed at least once.
	sizes    map[O]uint64
	seen     map[O]bool
	counting map[O]bool
}

func newCommandTree[O comparable](kids func(O) []O) *commandTree[O] {
	return &commandTree[O]{kids: kids, sizes: map[O]uint64{}, seen: map[O]bool{}, counting: map[O]bool{}}
}

// visit lists o and what is below it with list, or counts them when the
// limit is reached and o is listed elsewhere.
func (t *commandTree[O]) visit(o O, list func()) {
	if t.listed >= uint64(commandLimit) && t.seen[o] {
		t.missing = addCounts(t.missing, t.count(o))
		return
	}
	t.seen[o] = true
	listed, missing := t.listed, t.missing
	list()
	if t.missing == missing {
		t.sizes[o] = t.listed - listed
	}
}

// add records one listed command.
func (t *commandTree[O]) add() { t.listed++ }

// count is the number of commands at and below o, each object read once.
func (t *commandTree[O]) count(o O) uint64 {
	if n, ok := t.sizes[o]; ok {
		return n
	}
	if t.counting[o] {
		t.more = true
		return 0
	}
	goStep()
	t.counting[o] = true
	n := uint64(1)
	for _, k := range t.kids(o) {
		n = addCounts(n, t.count(k))
	}
	delete(t.counting, o)
	t.sizes[o] = n
	return n
}

// addCounts adds without passing the largest number.
func addCounts(a, b uint64) uint64 {
	if a > math.MaxUint64-b {
		return math.MaxUint64
	}
	return a + b
}

// notice says how many commands of program are not listed, "" when all are.
func (t *commandTree[O]) notice(program string) string {
	if t.missing == 0 {
		return ""
	}
	tag("EF-20")
	about := ""
	if t.more || t.missing == math.MaxUint64 {
		about = "more than "
	}
	name := "this program"
	if program != "" {
		name = strconv.Quote(program)
	}
	return fmt.Sprintf("%s has groups that share subcommands, so one command has many paths: %s commands are listed, %s%s are not", name, groupDigits(t.listed), about, groupDigits(t.missing))
}

// groupDigits writes 1234567 as 1,234,567.
func groupDigits(n uint64) string {
	s := strconv.FormatUint(n, 10)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// OverrideTree lowers the command limit and counts the steps of the
// recursive questions, for tests that index a program (the returned
// function restores both).
func OverrideTree(limit int, step func()) func() {
	oldLimit, oldStep := commandLimit, goStepHook
	commandLimit, goStepHook = limit, step
	return func() { commandLimit, goStepHook = oldLimit, oldStep }
}
