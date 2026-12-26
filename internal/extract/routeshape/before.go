package routeshape

import (
	"encoding/json"
	"regexp"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
)

// Before is the middleware registered before a route's handler as its
// attributes list it (row SM-35): Runs in the order it runs, MayRun with
// why it may not. It says what the code registers, not what any of it
// does.
type Before struct {
	Runs   []Step      `json:"runs"`
	MayRun []BeforeMay `json:"may_run"`
}

// BeforeMay is middleware, or a router or handler registered earlier,
// that runs before the handler for some requests or registrations only.
type BeforeMay struct {
	Step
	Cause BeforeCause `json:"cause"`
	// Text is the cause as one sentence.
	Text string `json:"text"`
}

// BeforeCause is why something registered before a route may not run.
type BeforeCause string

const (
	BeforeConditional    BeforeCause = "conditional"
	BeforeSomeRouters    BeforeCause = "some_routers"
	BeforeOrder          BeforeCause = "order"
	BeforePath           BeforeCause = "path"
	BeforeFirstArgument  BeforeCause = "first_argument"
	BeforeReceivesRouter BeforeCause = "receives_router"
	BeforeEarlierRouter  BeforeCause = "earlier_router"
	BeforeEarlierHandler BeforeCause = "earlier_handler"
	BeforeNotMounted     BeforeCause = "not_mounted"
	BeforeOther          BeforeCause = "other"
)

var beforeCauses = []struct {
	cause BeforeCause
	match *regexp.Regexp
	text  string
}{
	{BeforeConditional, regexp.MustCompile(`^conditional (registration|layer)`), "Registered only under a condition"},
	{BeforeSomeRouters, regexp.MustCompile(`^(declared|applied) on some mount chains only$`), "Registered on only some of the routers that lead here"},
	{BeforeOrder, regexp.MustCompile(`^order relative to the route`), "Registered in another file or function, so it may come after this route"},
	{BeforePath, regexp.MustCompile(`^route parameter (\S+) may match (\S+)$`), "Runs only when $1 is \"$2\""},
	{BeforePath, regexp.MustCompile(`^dynamic path (.+)$`), "Its path is built at run time: $1"},
	{BeforePath, regexp.MustCompile(`^path (\S+) `), "Runs only for requests that match $1"},
	{BeforePath, regexp.MustCompile(`^route path (\S+) `), "Runs only for some of the requests that match $1"},
	{BeforeFirstArgument, regexp.MustCompile(`^first argument (.+) may be a path$`), "$1 may be a path instead of middleware"},
	{BeforeReceivesRouter, regexp.MustCompile(`^passed to (.+), which may register middleware$`), "$1 receives the app or router and may register middleware on it"},
	{BeforeEarlierRouter, regexp.MustCompile(`^router (.+?) mounted earlier`), "The router $1 is registered earlier and may answer first"},
	{BeforeEarlierHandler, regexp.MustCompile(`^earlier route handler `), "This route handler is registered earlier and may answer first"},
	{BeforeNotMounted, regexp.MustCompile(`^not mounted`), "Graphvein couldn't find where the router is mounted, so middleware registered above it isn't listed"},
	{BeforeOther, regexp.MustCompile(`^spread argument$`), "The list may hold more than one middleware"},
	{BeforeOther, regexp.MustCompile(`^more than (\d+) mount chains$`), "The router is mounted in more than $1 ways, and Graphvein reads the first $1"},
}

// BeforeHandler reads the middleware attributes of a route; nil when it
// has none.
func BeforeHandler(n contract.Node) *Before {
	out := &Before{Runs: []Step{}, MayRun: []BeforeMay{}}
	line := 1
	if n.Span != nil {
		line = n.Span.StartLine
	}
	type entry struct {
		Name       string        `json:"name"`
		Expression string        `json:"expression"`
		Reason     string        `json:"reason"`
		File       string        `json:"file"`
		Span       contract.Span `json:"span"`
	}
	list := func(key string) []entry {
		v, ok := n.Attributes[key]
		if !ok {
			return nil
		}
		data, err := json.Marshal(v)
		var es []entry
		if err != nil || json.Unmarshal(data, &es) != nil {
			return nil
		}
		return es
	}
	step := func(e entry) Step {
		st := Step{File: e.File, Line: e.Span.StartLine, Function: e.Name}
		if st.Function == "" {
			st.Function = e.Expression
		}
		if st.File == "" {
			st.File, st.Line = n.File, line
		}
		return st
	}
	may := func(e entry) {
		m := BeforeMay{Step: step(e), Cause: BeforeOther, Text: e.Reason}
		for _, c := range beforeCauses {
			if at := c.match.FindStringSubmatchIndex(e.Reason); at != nil {
				m.Cause, m.Text = c.cause, string(c.match.ExpandString(nil, c.text, e.Reason, at))
				break
			}
		}
		out.MayRun = append(out.MayRun, m)
	}
	for _, key := range []string{"mounted_middleware", "layers", "param_callbacks"} {
		for _, e := range list(key) {
			if e.Reason != "" {
				may(e)
			} else {
				out.Runs = append(out.Runs, step(e))
			}
		}
	}
	if own, ok := n.Attributes["middleware"]; ok {
		data, _ := json.Marshal(own)
		var names []string
		if json.Unmarshal(data, &names) == nil {
			for _, name := range names {
				if strings.TrimSpace(name) != "" {
					out.Runs = append(out.Runs, Step{File: n.File, Line: line, Function: name})
				}
			}
		}
	}
	for _, key := range []string{"mounted_middleware_unknown", "layers_unknown"} {
		for _, e := range list(key) {
			may(e)
		}
	}
	if len(out.Runs)+len(out.MayRun) == 0 {
		return nil
	}
	return out
}
