package routes

import "strings"

// SpringRow is one row of the Spring MVC claim contract
// (docs/contract/claims/spring-mvc.md, ADR 0118). Forms are phrases the
// row's text must name; Tags are the tags the code reports through
// springTag (TestSpringContract keeps table, document and code 1:1).
type SpringRow struct {
	ID    string
	Forms []string
	Tags  []string
}

// SpringContract lists the rows in document order.
var SpringContract = []SpringRow{
	{"SM-F1", []string{"BE-2", "`route_registration_unread`"}, []string{"SM-F1"}},
	{"SM-A1", []string{"JLS 6.4.1", "single-type import", "on-demand import"}, []string{"SM-A1/import", "SM-A1/star", "SM-A1/qualified", "SM-A1/repository", "SM-A1/hidden"}},
	{"SM-K1", []string{"JLS 15.29", "`static final`"}, []string{"SM-K1/literal", "SM-K1/constant"}},
	{"SM-C1", []string{"`@RestController`"}, []string{"SM-C1"}},
	{"SM-C2", []string{"`@Controller`", "`@ResponseBody`", "`ResponseEntity`"}, []string{"SM-C2/class", "SM-C2/method", "SM-C2/inherited", "SM-C2/entity", "SM-C2/async", "SM-C2/void"}},
	{"SM-M1", []string{"`@GetMapping`"}, []string{"SM-M1"}},
	{"SM-M2", []string{"`@RequestMapping`", "`ANY`", "union"}, []string{"SM-M2/methods", "SM-M2/any"}},
	{"SM-P1", []string{"`value`", "`path`", "array"}, []string{"SM-P1"}},
	{"SM-P2", []string{"class-level", "exactly one `/`"}, []string{"SM-P2"}},
	{"SM-P3", []string{"`{name}`", "`{name:regex}`", "`**`", "`{*name}`"}, []string{"SM-P3/variable", "SM-P3/regex", "SM-P3/catchall"}},
	{"SM-P4", []string{"`server.servlet.context-path`", "`spring.mvc.servlet.path`", "`spring.webflux.base-path`", "`spring.profiles.active`", "`spring.config.import`"}, []string{"SM-P4/prefix", "SM-P4/profile", "SM-P4/server", "SM-P4/missing"}},
	{"SM-P5", []string{"`addPathPrefix`", "`setContextPath`"}, []string{"SM-P5"}},
	{"SM-P6", []string{"every scanned text file", "`SERVER_SERVLET_CONTEXT_PATH`", "SM-V8"}, []string{"SM-P6"}},
	{"SM-X1", []string{"`@Profile`", "`@ConditionalOn...`"}, []string{"SM-X1"}},
	{"SM-X2", []string{"`@SpringBootApplication`"}, []string{"SM-X2"}},
	{"SM-X3", []string{"`params`", "`headers`", "`consumes`", "`produces`"}, []string{"SM-X3"}},
	{"SM-H1", []string{"`exposes_route`"}, []string{"SM-H1"}},
	{"SM-L1", []string{"`HEAD`"}, nil},
	{"SM-L2", []string{"trailing slash"}, []string{"SM-L2/6", "SM-L2/5", "SM-L2/unknown"}},
	{"SM-L3", []string{"SM-V3"}, nil},
	{"SM-L4", []string{"ambiguous"}, nil},
	{"SM-R1", []string{"interface"}, []string{"SM-R1"}},
	{"SM-R2", []string{"abstract", "neither `@RestController` nor `@Controller`"}, []string{"SM-R2/abstract", "SM-R2/plain", "SM-R2/inner"}},
	{"SM-R3", []string{"inherits"}, []string{"SM-R3/mappings", "SM-R3/unread", "SM-R3/client"}},
	{"SM-R4", []string{"composed annotation"}, []string{"SM-R4"}},
	{"SM-R5", []string{"`ModelAndView`", "view"}, []string{"SM-R5"}},
	{"SM-R6", []string{"`route_dynamic_pattern`", "SpEL", "`${`"}, []string{"SM-R6/value", "SM-R6/form"}},
	{"SM-R7", []string{"`route_dynamic_methods`"}, []string{"SM-R7"}},
	{"SM-R8", []string{"`route_prefix_unresolved`", "UP-11"}, []string{"SM-R8"}},
	{"SM-R9", []string{"not known"}, []string{"SM-R9"}},
	{"SM-D", []string{"every other form"}, []string{"SM-D"}},
}

// springTagHook receives the row tags the code reports (nil outside tests).
var springTagHook func(tag string)

func springTag(tag string) {
	if springTagHook != nil {
		springTagHook(tag)
	}
}

// Path assumptions of Spring routes. The texts of SM-V1 to SM-V7 are
// approved (2026-12-23); none has an adjudicated band, so a link through one
// has the confidence of the pending band.
const (
	// AssumeSpringContextPath: SM-V1.
	AssumeSpringContextPath = "SM-V1"
	// AssumeSpringSlash: SM-V2, stated on a link, never on a path entry.
	AssumeSpringSlash = "SM-V2"
	// AssumeSpringRegex: SM-V3.
	AssumeSpringRegex = "SM-V3"
	// AssumeSpringSupertype: SM-V4.
	AssumeSpringSupertype = "SM-V4"
	// AssumeSpringScanned: SM-V5.
	AssumeSpringScanned = "SM-V5"
	// AssumeSpringCondition: SM-V6, stated on a link, as SM-V3.
	AssumeSpringCondition = "SM-V6"
	// AssumeSpringOtherProfile: SM-V7.
	AssumeSpringOtherProfile = "SM-V7"
	// AssumeSpringServer: SM-V8, a configuration server the app reads.
	AssumeSpringServer = "SM-V8"
	// AssumeSpringImport: SM-V9, an import that is not in the repository.
	AssumeSpringImport = "SM-V9"
)

// The texts of the assumptions that name something of the path they stand
// on.
const (
	springContextPathText  = "no profile or environment variable changes the path prefix set in <file>"
	springImportText       = "the settings loaded from <import>, which aren't in the repository, don't add a path prefix"
	springServerText       = "the configuration server used in <file> doesn't add a path prefix"
	springOtherProfileText = "the app doesn't run with the profile <name>; if it did, <profile file> would put <x> in front of every path"
)

func init() {
	for id, text := range map[string]string{
		AssumeSpringContextPath:  strings.Replace(springContextPathText, "<file>", "the application's configuration file", 1),
		AssumeSpringSlash:        "the app uses a Spring version before 6, which also accepts a trailing slash",
		AssumeSpringRegex:        "the value sent matches the pattern the route asks for",
		AssumeSpringSupertype:    "the parent class of this controller, which isn't in the repository, adds no path prefix",
		AssumeSpringScanned:      "the app registers this controller and serves it from its root",
		AssumeSpringCondition:    "the call sends the parameters or headers the route asks for",
		AssumeSpringImport:       "the settings the app loads from outside the repository don't add a path prefix",
		AssumeSpringServer:       "the configuration server the app uses doesn't add a path prefix",
		AssumeSpringOtherProfile: "the app doesn't run with a profile that would put another prefix in front of every path",
	} {
		PathAssumptionText[id] = text
		PathAssumptionPending[id] = true
	}
}
