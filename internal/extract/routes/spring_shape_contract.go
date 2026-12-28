package routes

// springShapeRow is one row of the Spring MVC route shape claim contract
// (docs/contract/claims/route-shape-spring.md, ADR 0139). Forms are the
// forms the row names; the code reports each through springShapeTag, and
// TestSpringShapeContract keeps table, document, code and fixture 1:1.
type springShapeRow struct {
	ID    string
	Forms []string
}

// The rows items carry as provenance.
const (
	springRowPath      = "SH-J1"
	springRowQuery     = "SH-J2"
	springRowImplicit  = "SH-J3"
	springRowObject    = "SH-J4"
	springRowHeader    = "SH-J5"
	springRowCookie    = "SH-J6"
	springRowBody      = "SH-J7"
	springRowMultipart = "SH-J8"
	springRowServlet   = "SH-J10"
	springRowJSON      = "SH-J12"
	springRowResponse  = "SH-J20"
)

// springShapeRows is the claim contract in table order. A form no row lists
// goes to the default row D: it claims nothing, and the section it would
// fill says so.
var springShapeRows = []springShapeRow{
	{"SH-J1", []string{"path:template", "path:typed", "path:none", "path:unknown-prefix", "path:catch-all"}},
	{"SH-J2", []string{"query:required", "query:default", "query:optional", "query:primitive", "query:form", "query:map"}},
	{"SH-J3", []string{"query:implicit"}},
	{"SH-J4", []string{"object:fields", "object:pageable", "object:not-read"}},
	{"SH-J5", []string{"header:named", "header:map"}},
	{"SH-J6", []string{"cookie:named"}},
	{"SH-J7", []string{"body:json", "body:text", "body:entity", "body:optional"}},
	{"SH-J8", []string{"multipart:file", "multipart:part"}},
	{"SH-J9", []string{"param:framework"}},
	{"SH-J10", []string{"servlet:header", "servlet:parameter", "servlet:other"}},
	{"SH-J11", []string{"param:custom", "param:supertype"}},
	{"SH-J12", []string{"json:record", "json:class", "json:renamed", "json:ignored", "json:one-way", "json:inherited", "json:hidden"}},
	{"SH-J13", []string{"lombok:accessors", "lombok:not-read"}},
	{"SH-J14", []string{"enum:constants", "enum:not-read"}},
	{"SH-J15", []string{"type:scalar", "type:list", "type:map", "type:optional", "type:date", "type:not-read"}},
	{"SH-J16", []string{"generic:filled", "generic:open"}},
	{"SH-J17", []string{"json:annotation", "json:constructor", "json:outside", "json:interface", "json:name-by-version"}},
	{"SH-J18", []string{"app:json", "app:json-type", "app:converter", "app:request-advice", "app:response-advice", "app:request-elsewhere", "app:binder"}},
	{"SH-J19", []string{"status:default", "status:annotation", "status:entity", "status:optional", "status:not-read"}},
	{"SH-J20", []string{"response:json", "response:text", "response:empty", "response:async", "response:written"}},
	{"SH-J21", []string{"state:complete", "state:none_found", "state:partial"}},
	{"SH-J22", []string{"validation:attribute"}},
	{"D", nil},
}

// springShapeTagHook receives the forms the code reports (nil outside
// tests).
var springShapeTagHook func(form string)

func springShapeTag(form string) {
	if springShapeTagHook != nil {
		springShapeTagHook(form)
	}
}
