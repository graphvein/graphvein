package logincheck

import (
	"fmt"
	"regexp"
	"strings"
)

// Cause is why a route's login check is not known (LC-20).
type Cause string

const (
	// CauseFramework: the routes of this framework have no rule yet.
	CauseFramework Cause = "framework"
	// CauseMount: the way from the server to the route's router is not
	// read, so what runs above it is not known.
	CauseMount Cause = "mount"
	// CauseFunction: a repository function on the way whose code was not
	// read or not followed to its end.
	CauseFunction Cause = "function"
	// CauseLibrary: a function of a package that is not on the list.
	CauseLibrary Cause = "library"
	// CauseCondition: it is registered or refuses under a condition.
	CauseCondition Cause = "condition"
	// CauseArgument: an argument that is no literal decides whether it
	// refuses.
	CauseArgument Cause = "argument"
	// CauseStatus: it answers with a status that is set at run time.
	CauseStatus Cause = "status"
	// CauseOrder: it may be registered after the route.
	CauseOrder Cause = "order"
	// CausePath: it runs for some paths only, and whether this route is
	// one of them is not read.
	CausePath Cause = "path"
	// CauseSomeWays: it runs on some of the ways that lead to the route.
	CauseSomeWays Cause = "some_ways"
	// CauseAfterWrite: it stands after a table write or an outbound call.
	CauseAfterWrite Cause = "after_write"
	// CauseSomeRequests: it asks for a login for some requests only, and the
	// code shows that they are told apart by the request itself.
	CauseSomeRequests Cause = "some_requests"
	// CauseSomeCases: it refuses on one way and may not on another, and the
	// condition between them is not read.
	CauseSomeCases Cause = "some_cases"
	// CauseOtherService: it hands the credential to another service and hangs
	// on the answer. The detail is the address as written.
	CauseOtherService Cause = "other_service"
	// CauseApplication: it is registered on an application that is not
	// read, so it may be that of other routes.
	CauseApplication Cause = "application"
	// CauseOverride: the program may put another function in its place.
	CauseOverride Cause = "override"
	// CausePresence: it asks for a credential without testing its value.
	CausePresence Cause = "presence"
	// CauseCredential: it answers 401 or 403, and what it tests is not
	// read as a login.
	CauseCredential Cause = "credential"
	// CauseRules: a rule list, or a rule before the one that matches, is
	// built at run time.
	CauseRules Cause = "rules"
	// CauseHandler: the handler's code was not found or not read to its
	// end.
	CauseHandler Cause = "handler"
	// CauseReceivesApp: a function that is not read gets the app or router
	// and may register middleware on it.
	CauseReceivesApp Cause = "receives_app"
	// CauseProcedures: the route hands the request to the procedures of a
	// router, which have login checks of their own (LC-13).
	CauseProcedures Cause = "procedures"
	// The causes of a step that asks another service (LC-29 to LC-39). They
	// are found when a route is read (Settle), never stored.
	//
	// CauseAsksOpen: a failed call lets the request on.
	CauseAsksOpen Cause = "asks_open"
	// CauseAsksOwn: the call sends a login that is not the visitor's.
	CauseAsksOwn Cause = "asks_own"
	// CauseAsksRoute: the asked route does not refuse, or that is not known.
	CauseAsksRoute Cause = "asks_route"
	// CauseAsksValue: the asked route only looks whether a login is there.
	CauseAsksValue Cause = "asks_value"
	// CauseAsksUnplaced: the call has no link to a route.
	CauseAsksUnplaced Cause = "asks_unplaced"
	// CauseAsksSeveral: one of several asked routes does not refuse.
	CauseAsksSeveral Cause = "asks_several"
	// CauseAsksExternal: the service is not part of the project.
	CauseAsksExternal Cause = "asks_external"
	// CauseAsksLoop: the services ask each other.
	CauseAsksLoop Cause = "asks_loop"
	// CauseAsksCached: a stored answer may be used.
	CauseAsksCached Cause = "asks_cached"
	// CauseAsksBody: the content of the answer decides.
	CauseAsksBody Cause = "asks_body"
	// CauseAsksError: it stops the request with an error of its own.
	CauseAsksError Cause = "asks_error"
	// CauseAsksUnread: how the call is made is not read.
	CauseAsksUnread Cause = "asks_unread"
	// CauseUnread: some code on the way is not read, without a name.
	CauseUnread Cause = "unread"
)

// SomeBuilders is the detail of CauseSomeWays for the middleware of a tRPC
// procedure whose builder the code makes in several ways.
const SomeBuilders = "builders"

// Causes lists every cause in table order.
var Causes = []Cause{CauseFramework, CauseMount, CauseFunction, CauseLibrary, CauseCondition, CauseArgument, CauseStatus, CauseOrder, CausePath,
	CauseSomeWays, CauseAfterWrite, CauseSomeRequests, CauseSomeCases, CauseOtherService, CauseApplication, CauseOverride, CausePresence, CauseCredential, CauseRules, CauseHandler, CauseReceivesApp, CauseProcedures,
	CauseAsksOpen, CauseAsksOwn, CauseAsksRoute, CauseAsksValue, CauseAsksUnplaced, CauseAsksSeveral, CauseAsksExternal, CauseAsksLoop, CauseAsksCached, CauseAsksBody, CauseAsksError, CauseAsksUnread,
	CauseUnread}

// Open is the order in which reasons are shown: 0 for a step that was seen to
// refuse, 1 for one that ends a request with an answer that was not read or
// only looks for a login, 2 for code that may refuse one, 3 for a place that was
// not read and names no code.
func (c Cause) Open() int {
	switch c {
	case CauseStatus, CausePresence:
		return 1
	case CauseFunction, CauseLibrary, CauseHandler, CauseRules, CauseApplication, CauseOverride:
		return 2
	case CauseMount, CauseReceivesApp, CauseUnread, CauseFramework, CauseProcedures:
		return 3
	}
	return 0
}

var (
	// otherWork are names of steps that limit, compress or log a request, or
	// answer for another origin: none of it looks for a login.
	otherWork = regexp.MustCompile(`(?i)(?:body|payload|content|upload)[_-]?(?:size|limit|length)|gzip|brotli|compress|(?:^|[^a-z])cors(?:$|[^a-z])|cors(?:middleware|handler|filter|options)?$|logger|logging|(?:access|request|http)[_-]?logs?$|^log$|^log[_-]?(?:request|access|http)|morgan|pino`)
	// checkWord are words in the name of a check, for a step of the route's own.
	checkWord = regexp.MustCompile(`(?i)auth(?:[^o]|$|oriz)|login|signed_?in|requires?_?[a-z]|permission|current_?user|get_?user|guard|jwt|credential|api_?key`)
	// howOften says that a step limits how often a request may come.
	howOften  = regexp.MustCompile(`(?i)rate_?limit|throttl|slow_?down`)
	loginWord = regexp.MustCompile(`(?i)auth|login|session|token|user|permission|guard|jwt|credential|api_?key|csrf`)
)

// otherWork reports a step that a name tells apart from a login check.
func (r Reason) otherWork() bool {
	name := r.Name
	if name == "" {
		name = r.Function
	}
	return otherWork.MatchString(name) && !loginWord.MatchString(name)
}

// Rank orders reasons by what they decide: 0 a step of the route, its router or
// its dependencies whose name says that it checks who asks, 2 a step that does
// other work, 1 the rest.
func (r Reason) Rank() int {
	switch {
	case r.otherWork():
		return 2
	case (r.Place == PlaceRouter || r.Place == PlaceRoute || r.Place == PlaceDependency || r.Place == PlaceAnnotation) && checkWord.MatchString(r.Name) && !howOften.MatchString(r.Name):
		return 0
	}
	return 1
}

// Where writes a place as a reader finds it: "server/index.ts:239".
func Where(file string, line int) string {
	if file == "" {
		return ""
	}
	if line == 0 {
		return file
	}
	return fmt.Sprintf("%s:%d", file, line)
}

// does writes who does what: "Line 45 calls guard, which <what>" for a call
// in the handler, "guard (app.ts:12) <what>" for everything else.
func does(name, file string, line int, place Place, what string) string {
	if name == "" || strings.HasPrefix(name, "<inline") {
		name = "The code"
	}
	if place == PlaceHandler && name == "The code" && line > 0 {
		name = "a function"
	}
	if place == PlaceHandler && line > 0 {
		return fmt.Sprintf("Line %d calls %s, which %s", line, name, what)
	}
	if at := Where(file, line); at != "" && name == file {
		// A file that is the step itself, such as middleware.ts.
		name = at
	} else if at != "" && name == "The code" {
		name = "The function at " + at
	} else if at != "" {
		name += " (" + at + ")"
	}
	return name + " " + what
}

// asked names the service a step asks.
func asked(r Reason) string {
	if r.Asks == "" {
		return "another service"
	}
	return r.Asks
}

// ReasonText writes a reason as the page shows it after "Why:": the line or
// file, who does what, and what Graphvein could not read.
func ReasonText(r Reason) string {
	what := ""
	switch r.Cause {
	case CauseFramework:
		if r.Detail == "" {
			return "Graphvein doesn't read the login checks of this kind of route yet."
		}
		return "Graphvein doesn't read the login checks of " + r.Detail + " routes yet."
	case CauseMount:
		return "Graphvein found no place that serves this route's router. A login check there isn't listed."
	case CauseHandler:
		return "Graphvein couldn't read the handler to its end. It may hold a login check that isn't listed."
	case CauseUnread:
		return "Graphvein couldn't read all code that runs before this route."
	case CauseFunction:
		what = "may refuse a request without a login. Graphvein couldn't read its code to the end."
	case CauseLibrary:
		what = "is from a package that Graphvein doesn't know. It may refuse a request without a login."
		if r.Detail != "" {
			what = "is from the package " + r.Detail + ". Graphvein doesn't know whether it refuses a request without a login."
		}
	case CauseCondition:
		what = "runs only under a condition, so it may not run for this route."
		if r.Detail != "" {
			what = "runs only if " + r.Detail + "."
		}
	case CauseArgument:
		what = "refuses a request or lets it through depending on a value that is only decided while the program runs."
		if r.Detail != "" {
			what = "refuses a request or lets it through depending on " + r.Detail + ", which is only decided while the program runs."
		}
	case CauseStatus:
		what = "may refuse a request without a login. Its answer is only decided while the program runs."
		if r.Detail != "" {
			what = "stops a request without a login with an error, because " + r.Detail + "."
		}
	case CauseOrder:
		what = "is registered in another function or file, so it may come after this route."
	case CausePath:
		what = "runs only for some paths. Graphvein couldn't read whether this route is one of them."
	case CauseSomeWays:
		what = "runs on only some of the routers that lead to this route."
		if r.Detail == SomeBuilders {
			what = "runs on only some of the builders used for this procedure."
		}
	case CauseAfterWrite:
		what = "refuses a request without a login, but only after the handler has changed data."
		if r.Detail != "" {
			what = "refuses a request without a login, but only after " + r.Detail + "."
		}
	case CauseSomeRequests:
		what = "refuses some requests without a login and lets others through."
	case CauseSomeCases:
		what = "refuses a request without a login in some cases. Graphvein couldn't read in which."
	case CauseOtherService:
		what = "asks another service"
		if r.Detail != "" {
			what = "asks " + r.Detail
		}
		if r.When != "" {
			what += " and refuses when " + r.When + "."
		} else {
			what += " and decides by the answer."
		}
	case CauseApplication:
		what = "is registered on an application that Graphvein couldn't identify, so it may not run for this route."
	case CauseOverride:
		what = "may be replaced by another function when the program starts."
		if r.Detail != "" {
			what = "is replaced at " + r.Detail + ". Graphvein doesn't know whether that applies to this route."
		}
	case CausePresence:
		what = "only looks whether a credential is there, not whether it is valid."
		if r.Detail != "" {
			what = "only looks whether " + r.Detail + " is there, not whether it is valid."
		}
	case CauseCredential:
		what = "may refuse a request. Graphvein couldn't read whether it looks for a login."
		if r.Detail != "" {
			what = "may answer " + r.Detail + ". Graphvein couldn't read whether it looks for a login."
		}
	case CauseRules:
		what = "holds rules that are only decided while the program runs."
	case CauseReceivesApp:
		what = "receives the app and may add a login check that Graphvein didn't see."
	case CauseProcedures:
		what = "hands the request to tRPC procedures. Each procedure is listed with its own login check."
	case CauseAsksOpen:
		what = "lets the request through when " + asked(r) + " doesn't answer."
	case CauseAsksOwn:
		what = "asks " + asked(r) + " with a login of its own (" + r.Detail + "), which may be accepted without a login of the visitor."
	case CauseAsksRoute:
		switch State(r.When) {
		case NoneSeen:
			what = "asks " + r.Detail + ", where Graphvein saw no login check."
		case Seen:
			what = "asks " + r.Detail + ", which doesn't answer 401 or 403 to a request without a login."
		default:
			what = "asks " + r.Detail + ". Whether that refuses a request without a login is not known."
		}
	case CauseAsksValue:
		to := r.Detail
		if to == "" {
			to = "another service"
		}
		what = "asks " + to + ", which looks whether a login is there. Graphvein saw no test of its value."
	case CauseAsksUnplaced:
		what = "asks another service. Graphvein couldn't tell which one."
		if r.Detail != "" {
			what = "asks another service at " + r.Detail + ". Graphvein couldn't tell which one that is."
		}
	case CauseAsksSeveral:
		number, all := r.Detail, "all"
		if number == "2" {
			all = "both"
		}
		if number == "" {
			number = "several"
		}
		what = "asks one of " + number + " routes, and not " + all + " refuse a request without a login."
	case CauseAsksExternal:
		what = "asks " + r.Detail + ", which is not part of this project."
	case CauseAsksLoop:
		what = "asks " + r.Detail + ", whose login check leads back to this route."
	case CauseAsksCached:
		what = "may use a stored answer instead of asking " + asked(r) + "."
	case CauseAsksBody:
		what = "decides by the content of the answer from " + asked(r) + ", which is only known while the program runs."
	case CauseAsksError:
		what = "stops a request without a login with an error, not with 401 or 403."
	case CauseAsksUnread:
		what = "asks " + asked(r) + ". Graphvein couldn't read all that the call sends, or how its answer is used."
	default:
		return "Graphvein couldn't read all code that runs before this route."
	}
	return does(r.Name, r.File, r.Line, r.Place, what)
}

// Why is the state's short reason, as the page shows it after "Why:"; ""
// for a check, which speaks for itself.
func (r Result) Why() string {
	switch r.State {
	case NotKnown:
		if len(r.Reasons) > 0 {
			return ReasonText(r.Reasons[0])
		}
		return ReasonText(Reason{Cause: CauseUnread})
	case NoneSeen:
		switch {
		case r.Opened != nil && r.Opened.File != "":
			return fmt.Sprintf("%s opens this route with %s.", Where(r.Opened.File, r.Opened.Line), r.Opened.Text)
		case len(r.Off) > 0:
			o := r.Off[0]
			return does(o.Name+" with "+o.Detail, o.File, o.Line, o.Place, "turns its login check off.")
		case len(r.Reads) > 0:
			o := r.Reads[0]
			return does(o.Name, o.File, o.Line, o.Place, "reads the login and lets a request without one through.")
		}
		switch r.Outside {
		case "":
			return "Graphvein read the handler and everything that runs before it and found no login check."
		case OutsideFiles:
			return "This route serves files. Graphvein read everything that runs before it and found no login check."
		}
		return "The handler belongs to the package " + r.Outside + ". Graphvein read everything that runs before it and found no login check."
	}
	return ""
}

// The assumptions of the contract. Their texts are those of the claims file.
const (
	// AssumesMethod: a method named in an expression refuses a request
	// without a signed-in user. Value: the method.
	AssumesMethod = "LC-V1"
	// AssumesConfiguration: no other security configuration answers the
	// path first. Value: the path.
	AssumesConfiguration = "LC-V2"
	// AssumesProfile: the application runs without a profile. Value: the
	// profile.
	AssumesProfile = "LC-V3"
	// AssumesPackage: a package does what its documentation says. Value:
	// the package.
	AssumesPackage = "LC-V4"
	// AssumesSetting: a value of the program that a credential is compared
	// with is not empty. Value: the value as written.
	AssumesSetting = "LC-V6"
	// AssumesFilter: a filter of the application signs nobody in without
	// valid credentials. Value: the filter.
	AssumesFilter = "LC-V5"
	// AssumesEmpty: a setting that lets a visitor in keeps the empty value
	// the code gives it. Value: the setting.
	AssumesEmpty = "LC-V8"
	// AssumesReaches: a call reaches the route it is linked to. Value: the
	// whole sentence.
	AssumesReaches = "LC-V7"
	// AssumesValue: the application runs with the value that a file of the
	// repository gives a setting. Value: the setting and the file.
	AssumesValue = "LC-V9"
	// AssumesGlobal: a global variable holds the object that the one place
	// of the repository which sets it gives it. Value: the variable and the
	// file that sets it.
	AssumesGlobal = "LC-V10"
)

// AssumptionIDs lists the assumptions in table order.
var AssumptionIDs = []string{AssumesMethod, AssumesConfiguration, AssumesProfile, AssumesPackage, AssumesFilter, AssumesSetting, AssumesReaches, AssumesEmpty, AssumesValue, AssumesGlobal}

// Assume is an assumption with its value filled in.
func Assume(id, value string) Assumption {
	return Assumption{ID: id, Text: AssumptionText(id, value)}
}

// AssumptionText is the sentence of an assumption; "" for an unknown id.
func AssumptionText(id, value string) string {
	switch id {
	case AssumesMethod:
		return value + " refuses a request without a signed-in user"
	case AssumesConfiguration:
		return "no other security configuration answers " + value + " first"
	case AssumesProfile:
		return "the application runs without the profile " + value
	case AssumesFilter:
		return value + " signs in only requests with valid credentials"
	case AssumesPackage:
		return value + " refuses a request without a login, as its documentation says"
	case AssumesSetting:
		return value + " is not empty"
	case AssumesEmpty:
		return value + " is empty"
	case AssumesReaches:
		return value
	case AssumesGlobal:
		return value + " is the object that the program uses"
	case AssumesValue:
		return "the app runs with the value of " + value
	}
	return ""
}
