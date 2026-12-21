package routes

import (
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// codeRegistrationUnread is the diagnostic of a FastAPI or Starlette
// registration Graphvein finds but stores no route for (rows FP-2 and
// FP-3; the Couldn't read page lists it, row CR-46). Its message is the
// registration, its reason in parentheses and the span, in the documented
// `<expression> at L:C-L:C` form.
const codeRegistrationUnread = "route_registration_unread"

// FastAPIUnreadRow is one row of the fastapi-registrations-read claim
// table (docs/extract/routes.md, "Registrations inside functions and
// websocket routes (T127)"). Forms are phrases the row's text must name;
// Tags are the tags the code reports through fpTag
// (TestFastAPIUnreadContract keeps the table, the document and the code
// 1:1).
type FastAPIUnreadRow struct {
	ID    string
	Forms []string
	Tags  []string
}

// FastAPIUnreadContract lists the rows in document order.
var FastAPIUnreadContract = []FastAPIUnreadRow{
	{"FP-1", []string{"a parameter of a module-level helper", "exactly one bound call", "unconditional", "module level or in a started function's own body", "router factory"}, []string{"FP-1/helper"}},
	{"FP-2", []string{"`route_registration_unread`", "a parameter of the enclosing function", "not a read FastAPI app or router", "imports `fastapi` or `starlette`"}, []string{"FP-2/parameter", "FP-2/receiver"}},
	{"FP-3", []string{"`websocket`", "`websocket_route`", "`add_api_websocket_route`", "`add_websocket_route`", "HTTP routes in contract v1"}, []string{"FP-3/websocket"}},
	{"FP-D", []string{"every other form"}, nil},
}

// fpTagHook receives the row tags the code reports (nil outside tests).
var fpTagHook func(tag string)

func fpTag(tag string) {
	if fpTagHook != nil {
		fpTagHook(tag)
	}
}

// importsFastAPI reports a file importing fastapi or starlette: only there
// is a registration on an unread receiver listed (row FP-2), so another
// framework's `@app.get` (Flask) is not.
func importsFastAPI(imports []facts.Import) bool {
	for _, imp := range imports {
		root, _, _ := strings.Cut(imp.Module, ".")
		if root == "fastapi" || root == "starlette" {
			return true
		}
	}
	return false
}

// registrationText names a registration as written: receiver, method and
// its path argument (`router.websocket("/ws")`), whitespace compacted.
func registrationText(syntax facts.PythonRoute) string {
	c := syntax.Call
	text := facts.CompactPython(c.Receiver.Text) + "." + c.Method + "("
	if pattern, ok := argument(syntax.Expression, "path", 0); ok {
		text += facts.CompactPython(pattern.Text)
	} else if len(syntax.Expression.Args) > 0 {
		text += facts.CompactPython(syntax.Expression.Args[0].Text)
	}
	text += ")"
	if syntax.Decorator {
		text = "@" + text
	}
	return text
}
