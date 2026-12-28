package pages

import (
	"fmt"
	"regexp"
	"runtime"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Instruction is the text a user copies into their agent. program starts
// Graphvein and target is the folder, or the options that name a member of a
// project; both come from Quote.
func Instruction(program, target string) string {
	where := "Run"
	if target == inFolder {
		where = "In the folder of the repository, run"
	}
	hint := ""
	if windowsPath.MatchString(program) {
		hint = "In PowerShell, write & and a space before the quoted program.\n"
	}
	return fmt.Sprintf(`Write the overview page of this repository for Graphvein.
1. %[3]s: %[1]s task show overview %[2]s
2. It prints the facts, the rules and the form of the answer. Follow them.
3. Save the answer in a file outside the repository with your file tool, not with echo, and run: %[1]s task submit overview %[2]s --file "<that file>" --agent "<your name>" --model "<your model>"
%[4]sIf it lists problems, correct them and send the whole answer again.
`, program, target, where, hint)
}

// windowsPath is a quoted program on a Windows drive.
var windowsPath = regexp.MustCompile(`^"[A-Za-z]:/`)

// inFolder is the target of a folder whose path a shell would expand.
const inFolder = "."

// Quote writes a path so that the shell an agent uses takes it as one word
// and expands nothing in it. On Windows it has the form C:/shop, which Git
// Bash, PowerShell and cmd.exe all read as an argument. They expand different
// characters there, and no quoting serves all three, so a path that holds one
// gives false.
func Quote(path string) (string, bool) { return quote(path, runtime.GOOS == "windows") }

func quote(path string, windows bool) (string, bool) {
	if strings.ContainsFunc(path, hidden) {
		return "", false
	}
	if windows {
		return `"` + strings.ReplaceAll(path, `\`, "/") + `"`, !strings.ContainsAny(path, "$`%\"")
	}
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "$", `\$`, "`", "\\`").Replace(path) + `"`, true
}

// Program is how the instruction starts Graphvein, Folder how it names a
// repository's folder and Name how it names a member of a project.
func Program(path string) string { return program(path, runtime.GOOS == "windows") }
func Folder(path string) string  { return quoteOr(path, inFolder) }
func Name(name string) string    { return quoteOr(name, `"<name of the repository>"`) }

// program leaves a plain Windows path bare: PowerShell takes a quoted word at
// the start of a line for a text and does not run it. A path that needs quotes
// keeps them, and Instruction then says what PowerShell wants.
func program(path string, windows bool) string {
	if bare := strings.ReplaceAll(path, `\`, "/"); windows && plainPath.MatchString(bare) {
		return bare
	}
	if q, ok := quote(path, windows); ok && path != "" {
		return q
	}
	return "graphvein"
}

var plainPath = regexp.MustCompile(`^[A-Za-z]:/[A-Za-z0-9._/-]+$`)

func quoteOr(s, other string) string {
	if q, ok := Quote(s); ok && s != "" {
		return q
	}
	return other
}

// ReportedName checks the name an agent gives for itself or its model. It is
// shown on the page, so it is a short name and nothing else.
func ReportedName(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) > 60 || strings.Contains(s, "://") || strings.Contains(strings.ToLower(s), "graphvein") {
		return "", false
	}
	for _, r := range s {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune(" ._-:/@+()[]", r) {
			return "", false
		}
	}
	return s, true
}
