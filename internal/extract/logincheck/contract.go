package logincheck

import "strings"

// Row is one row of the login check claim contract
// (docs/contract/claims/login-checks.md). Forms are the values of the
// model the row covers, written "group:value"; every constant of the model
// is the form of exactly one row (TestContractTable checks it). Built says
// that an extractor of this version reads the row.
type Row struct {
	ID    string
	Title string
	Forms []string
	Built bool
}

// Rows is the claim contract in table order. A form no row lists goes to
// the default row LC-D: not known.
var Rows = []Row{
	{"LC-1", "the way of a request", placeForms(), true},
	{"LC-2", "reading a credential", nil, true},
	{"LC-3", "refusing without one", nil, true},
	{"LC-4", "a factory with literal arguments", nil, true},
	{"LC-5", "Express middleware", nil, true},
	{"LC-6", "gin and chi middleware", nil, true},
	{"LC-7", "net/http wrapper", nil, true},
	{"LC-8", "FastAPI dependency", nil, true},
	{"LC-9", "FastAPI router subclass and class-based route", nil, true},
	{"LC-10", "Axum extractor and from_fn layer", nil, true},
	{"LC-11", "Next.js handler", nil, true},
	{"LC-12", "Next.js middleware file", nil, true},
	{"LC-13", "tRPC procedure", nil, true},
	{"LC-14", "Spring rule list", nil, true},
	{"LC-15", "Spring method annotation", nil, true},
	{"LC-16", "Spring expression that calls a bean", nil, true},
	{"LC-17", "NestJS guard", nil, false},
	{"LC-18", "a library of the closed list", nil, true},
	{"LC-19", "a spec validator", nil, false},
	{"LC-20", "not read or not decided", append(causeForms(), "state:"+string(NotKnown)), true},
	{"LC-21", "reads a login and lets requests without one through", nil, true},
	{"LC-22", "none seen", []string{"state:" + string(NoneSeen)}, true},
	{"LC-23", "marked as a login check", []string{"state:" + string(Declared)}, true},
	{"LC-24", "marked as open on purpose", nil, true},
	{"LC-25", "tables written", nil, true},
	{"LC-26", "several ways to one route", []string{"state:" + string(Seen)}, true},
	{"LC-27", "echo middleware", nil, true},
	{"LC-28", "server action", nil, true},
	{"LC-29", "a check that asks another service", nil, true},
	{"LC-30", "the call that is asked", clientForms(), true},
	{"LC-31", "what the answer does", append(answerForms(), "cause:"+string(CauseAsksBody), "cause:"+string(CauseAsksError), "cause:"+string(CauseAsksUnread)), true},
	{"LC-32", "a failed call lets the request on", []string{"cause:" + string(CauseAsksOpen)}, true},
	{"LC-33", "another login is sent", []string{"cause:" + string(CauseAsksOwn)}, true},
	{"LC-34", "the other route does not decide it", []string{"cause:" + string(CauseAsksRoute), "cause:" + string(CauseAsksValue)}, true},
	{"LC-35", "no route, or several", []string{"cause:" + string(CauseAsksUnplaced), "cause:" + string(CauseAsksSeveral)}, true},
	{"LC-36", "what it rests on", nil, true},
	{"LC-37", "a service outside the project", []string{"cause:" + string(CauseAsksExternal)}, true},
	{"LC-38", "services that ask each other", []string{"cause:" + string(CauseAsksLoop)}, true},
	{"LC-39", "a stored answer", []string{"cause:" + string(CauseAsksCached)}, true},
	{"LC-40", "in front of a route", []string{"front:routes", "front:asked", "front:others"}, true},
	{"LC-41", "a published port", []string{"port:published", "port:none", "port:host_network", "port:unread"}, true},
	{"LC-42", "nginx auth_request", []string{"gateway:auth_request", "gateway:auth_basic", "gateway:open", "gateway:unread"}, true},
	{"LC-43", "a helper that gives its refusal back", givenForms(), true},
	{"LC-44", "a value made of a login that is not there", nil, true},
	{"LC-45", "a library's object in a global variable", nil, true},
	{"LC-46", "several checks", nil, true},
	{"LC-47", "an answer that code which is not read makes", nil, true},
	{"LC-48", "headers in the hands of code that is not read", nil, true},
	{"LC-49", "code that several callers use", nil, true},
	{"LC-50", "a login that is read for a label", nil, true},
	{"LC-51", "a promise that nothing waits for", nil, true},
	{"LC-52", "an error that finally takes", nil, true},
	{"LC-53", "several paths of one route", nil, true},
	{"LC-54", "a function that other code runs", nil, true},
	{"LC-V1", "assumption: the method refuses", []string{"assumption:" + AssumesMethod}, true},
	{"LC-V2", "assumption: no other configuration", []string{"assumption:" + AssumesConfiguration}, true},
	{"LC-V3", "assumption: without the profile", []string{"assumption:" + AssumesProfile}, true},
	{"LC-V4", "assumption: the package's documentation", []string{"assumption:" + AssumesPackage}, true},
	{"LC-V5", "assumption: the filter signs in valid credentials only", []string{"assumption:" + AssumesFilter}, true},
	{"LC-V6", "assumption: the setting is set", []string{"assumption:" + AssumesSetting}, true},
	{"LC-V7", "assumption: the call reaches the route", []string{"assumption:" + AssumesReaches}, true},
	{"LC-V8", "assumption: the setting is empty", []string{"assumption:" + AssumesEmpty}, true},
	{"LC-V9", "assumption: the value of the configuration file", []string{"assumption:" + AssumesValue}, true},
	{"LC-V10", "assumption: the global variable's object", []string{"assumption:" + AssumesGlobal}, true},
	{"LC-D", "everything else", nil, true},
}

func placeForms() []string {
	out := make([]string, len(Places))
	for i, p := range Places {
		out[i] = "place:" + string(p)
	}
	return out
}

// causeForms are the causes of row LC-20: all but those of the questions to
// another service, which have rows of their own.
func causeForms() []string {
	var out []string
	for _, c := range Causes {
		if !strings.HasPrefix(string(c), "asks_") {
			out = append(out, "cause:"+string(c))
		}
	}
	return out
}

// Given are the forms in which a helper gives its refusal to the route (row
// LC-43), in table order. The engine follows them as values; none has code of
// its own. TestLoginCheckFixture names a route for each.
var Given = []string{"function", "response", "flag", "union", "tuple", "members", "error"}

func givenForms() []string {
	out := make([]string, len(Given))
	for i, g := range Given {
		out[i] = "given:" + g
	}
	return out
}

func clientForms() []string {
	out := make([]string, len(Clients))
	for i, c := range Clients {
		out[i] = "client:" + c
	}
	return out
}

func answerForms() []string {
	out := make([]string, len(AskedAnswers))
	for i, a := range AskedAnswers {
		out[i] = "answer:" + a
	}
	return out
}
