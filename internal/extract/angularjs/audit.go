package angularjs

import (
	"bytes"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// The texts that can change a page's requests (rows AJ-R1 to AJ-R3). They
// are searched in the whole file, comments and strings included: a match
// refuses, so a text that is not code only loses a link.
var (
	interceptors = regexp.MustCompile(`\binterceptors\b`)
	replaced     = regexp.MustCompile(`\$provide\b|\$httpBackend\b|\$xhrFactory\b|\.\s*(?:provider|factory|service|value|constant|decorator)\s*\(\s*['"` + "`" + `]\$http['"` + "`" + `]|\$http['"]?\]?\s*:`)
	// computed is a service registered under a name that is not literal.
	computed  = regexp.MustCompile(`\.\s*(?:provider|factory|service|decorator)\s*\(\s*[^'"{)\s]`)
	transport = regexp.MustCompile(`\bXMLHttpRequest['"]?\]?\s*=[^=]|\bXMLHttpRequest['"]?\]?\s*(?:\.\s*prototype\b|\[\s*['"]prototype)|\bserviceWorker\b`)
	// writtenBase is a base element a script makes (row AJ-R6), but for
	// one with the page's own path.
	writtenBase = regexp.MustCompile(`(?i)<base\b|createElement\(\s*['"` + "`" + `]base['"` + "`" + `]`)
	// written is a member of `$http` the text assigns, or `$http` given to a
	// function that extends it; the reader finds the renamed ones.
	written  = regexp.MustCompile(`\$http\s*(?:\.\s*[A-Za-z_$][\w$]*|\[\s*['"` + "`" + `][^'"` + "`" + `]*['"` + "`" + `]\s*\])\s*[-+*/%&|?^]{0,3}=(?:[^=>]|$)|\b(?:extend|merge|assign|defineProperty|defineProperties|setPrototypeOf)\(\s*\$http\s*[,)]`)
	pageBase = regexp.MustCompile(`<base\s+href=(?:"'|'")\s*\+\s*(?:window\.|document\.)?location\.pathname\s*\+\s*(?:'"|"')`)
	// jquery and jqueryBanner are jQuery's published files, which make a
	// base element in a document of their own (jQuery.parseHTML).
	jquery       = regexp.MustCompile(`^jquery(-[0-9]+(\.[0-9]+)*)?(\.slim)?(\.min)?\.js$`)
	jqueryBanner = regexp.MustCompile(`^\s*/\*!\s*(?:\* )?jQuery (?:JavaScript Library )?v[0-9]+\.[0-9]+\.[0-9]+[^\n]*\n`)
	// angularName and banner are AngularJS's own published files.
	angularName = regexp.MustCompile(`^angular(-[a-z-]+)?(\.min)?\.js$`)
	banner      = regexp.MustCompile(`^\s*/\*[\s*]*@?(?:license\s+)?AngularJS v1\.[0-9]+\.[0-9]+[^\n]*\n[\s*]*\(c\) [^\n]*Google[^\n]*\n[\s*]*License: MIT`)
)

// audit names the row and the text of a file that can change the page's
// requests, "" when there is none. AngularJS's own files are not searched.
// changes are the writes to `$http` the script reader found in the file.
func audit(file string, src []byte, changes []facts.AngularJSChange) (string, string) {
	if angularName.MatchString(path.Base(file)) && banner.Match(src) {
		return "", ""
	}
	at := func(row string, found []int) (string, string) {
		line := 1 + strings.Count(string(src[:found[0]]), "\n")
		return row, strings.Join(strings.Fields(string(src[found[0]:found[1]])), " ") + " at " + file + ":" + strconv.Itoa(line)
	}
	if m := interceptors.FindIndex(src); m != nil {
		return at("AJ-R1", m)
	}
	if m := replaced.FindIndex(src); m != nil {
		return at("AJ-R2", m)
	}
	if len(changes) > 0 {
		return "AJ-R2", "a change of $http, " + changes[0].Text + " at " + file + ":" + strconv.Itoa(changes[0].Line)
	}
	if m := written.FindIndex(src); m != nil {
		return at("AJ-R2", m)
	}
	if bytes.Contains(src, []byte("angular")) {
		if m := computed.FindIndex(src); m != nil {
			return at("AJ-R2", m)
		}
	}
	if m := transport.FindIndex(src); m != nil {
		return at("AJ-R3", m)
	}
	if jquery.MatchString(path.Base(file)) && jqueryBanner.Match(src) {
		return "", ""
	}
	if m := writtenBase.FindIndex(pageBase.ReplaceAll(src, nil)); m != nil && path.Ext(file) != ".html" && path.Ext(file) != ".htm" {
		return "AJ-R6", "a base element that " + file + " may write"
	}
	return "", ""
}

// The module methods that register a name, by the set of names they share.
// Directives of one name add up, and so do run functions.
var registrars = map[string]string{"controller": "controller", "filter": "filter", "factory": "factory|service|value|constant|provider", "service": "factory|service|value|constant|provider"}

// registrationIndex holds what the texts of a page's scripts register, read
// once for all the names the page's calls ask for. It reads text as audit
// does: scripts that hold their module in another script's variable and
// inline scripts count, and so do comments.
type registrationIndex struct {
	texts []registeredText
	// reads counts the texts read; a test bounds it.
	reads int
}

// registeredText is one script. Methods are the words of registrars.
type registeredText struct {
	text string
	// named counts, by method and by name with its quote, the registrations
	// of a string.
	named map[[2]string]int
	// object is, by method, where the first object of names starts.
	object map[string]int
	// keys is, by name, where it last stands as a key.
	keys map[string]int
}

var (
	registerCall = regexp.MustCompile(`\.\s*(controller|filter|factory|service|value|constant|provider|register)\s*\(\s*(['"` + "`" + `{])`)
	keyName      = regexp.MustCompile(`([\w$]+)['"]?\s*[:(,}]`)
	plainKey     = regexp.MustCompile(`^[\w$]+$`)
)

func newRegistrationIndex(texts []string) *registrationIndex {
	x := &registrationIndex{}
	for _, text := range texts {
		x.reads++
		t := registeredText{text: text, named: map[[2]string]int{}, object: map[string]int{}, keys: map[string]int{}}
		for _, m := range registerCall.FindAllStringSubmatchIndex(text, -1) {
			method, quote := text[m[2]:m[3]], text[m[4]]
			if quote == '{' {
				if _, ok := t.object[method]; !ok {
					t.object[method] = m[1]
				}
				continue
			}
			if end := strings.IndexByte(text[m[1]:], quote); end >= 0 {
				t.named[[2]string{method, text[m[4] : m[1]+end+1]}]++
			}
		}
		if len(t.object) > 0 {
			for _, m := range keyName.FindAllStringSubmatchIndex(text, -1) {
				t.keys[text[m[2]:m[3]]] = m[2]
			}
		}
		x.texts = append(x.texts, t)
	}
	return x
}

// count is how often the texts register a name in the set of a call's own
// registration.
func (x *registrationIndex) count(kind, name string) int {
	set := registrars[kind]
	if set == "" {
		return 1
	}
	n := 0
	for _, t := range x.texts {
		object := -1
		for _, method := range append(strings.Split(set, "|"), "register") {
			for _, quote := range []string{"'", `"`, "`"} {
				if strings.Contains(name, quote) {
					continue
				}
				n += t.named[[2]string{method, quote + name + quote}]
			}
			if at, ok := t.object[method]; ok && (object < 0 || at < object) {
				object = at
			}
		}
		// An object of names: the text after it holds the name as a key. The
		// text after the first holds that after every other.
		if object < 0 {
			continue
		}
		if plainKey.MatchString(name) {
			if at, ok := t.keys[name]; ok && at >= object {
				n++
			}
			continue
		}
		x.reads++
		if regexp.MustCompile(`(?:^|[^\w$])['"]?` + regexp.QuoteMeta(name) + `['"]?\s*[:(,}]`).MatchString(t.text[object:]) {
			n++
		}
	}
	return n
}
