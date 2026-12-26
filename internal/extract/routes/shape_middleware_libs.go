package routes

import (
	"strings"

	"github.com/graphvein/graphvein/internal/extract/routeshape"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// What a library middleware does to a request it runs for (row SH-E38).
const (
	// libPasses: it never answers, or only with an error it passes to
	// next; a request it passes on reaches the handler with no status and
	// no Content-Type set and Express's own response methods.
	libPasses = "passes"
	// libAnswers: it may answer the request itself (Statuses lists the
	// statuses the table states); one it passes on is as for libPasses.
	libAnswers = "answers"
	// libUnread: it changes what the route sees or sends; Note says how.
	libUnread = "unread"
)

// MiddlewareLibrary is one entry of the closed table of library
// middleware (docs/contract/claims/route-shape-express.md, "Library
// middleware"), read from the package's published source at the release
// Audited names and run by scripts/oracle/express_shape/middleware under
// Express 4.21.1 and 5.1.0.
type MiddlewareLibrary struct {
	Module string
	// Export is the exported name ("default" for the module itself), or
	// "().single": a method of what calling the module returns.
	Export  string
	Audited string
	// Direct: the export is the middleware, not a function returning one.
	Direct bool
	Effect string
	// Statuses are answered by the library; StatusOption is the option
	// that replaces them when it is a number literal.
	Statuses     []string
	StatusOption string
	// Reads are the request sections it reads; nil for none.
	Reads []string
	// Options names the options that receive the response before the
	// handler runs ("" for the argument itself): a function given for one
	// must itself leave the response as it is (row SH-E39). Refuse names
	// options with which the entry does not hold. An entry with either
	// needs its options written as an object literal.
	Options []string
	Refuse  []string
	// Ends names options with which the library never passes a request
	// on; OptionsAt is the argument that holds the options.
	Ends      []string
	OptionsAt int
	// Express4 limits the entry to Express 4.
	Express4 bool
	// Callback: a function as last argument is called in place of
	// answering (passport.authenticate).
	Callback bool
	// Answers is a path the library answers itself.
	Answers string
	Note    string
}

var (
	libAll    = []string{routeshape.SectionQuery, routeshape.SectionHeader, routeshape.SectionCookie, routeshape.SectionBody}
	libHeader = []string{routeshape.SectionHeader}
	libCookie = []string{routeshape.SectionHeader, routeshape.SectionCookie}
	// What a request logger writes: the URL and every header.
	libLog   = []string{routeshape.SectionQuery, routeshape.SectionHeader, routeshape.SectionCookie}
	libQuery = []string{routeshape.SectionQuery}
)

// MiddlewareLibraries is the table, in document order. Libraries the
// extractor already read for other rows (body parsers, cookie-parser,
// cors, helmet, morgan, compression, celebrate, express-validator and
// express-openapi-validator) are in classify.
var MiddlewareLibraries = []MiddlewareLibrary{
	{Module: "express-pino-logger", Export: "default", Audited: "7.0.0", Effect: libPasses, Reads: libLog, Options: []string{"customProps", "genReqId"}},
	{Module: "pino-http", Export: "default", Audited: "11.0.0", Effect: libPasses, Reads: libLog, Options: []string{"customProps", "genReqId"}},
	{Module: "pino-http", Export: "pinoHttp", Audited: "11.0.0", Effect: libPasses, Reads: libLog, Options: []string{"customProps", "genReqId"}},
	{Module: "express-winston", Export: "logger", Audited: "4.2.0", Effect: libPasses, Reads: libAll, Options: []string{"ignoreRoute"}},
	{Module: "express-winston", Export: "errorLogger", Audited: "4.2.0", Effect: libPasses, Note: "an error handler: not called for a request without an error"},
	{Module: "response-time", Export: "default", Audited: "2.3.4", Effect: libPasses, Options: []string{""}},
	{Module: "express-request-id", Export: "default", Audited: "3.0.0", Effect: libPasses, Reads: libHeader, Refuse: []string{"headerName"}},
	{Module: "cls-rtracer", Export: "expressMiddleware", Audited: "2.6.3", Effect: libPasses, Reads: libHeader, Refuse: []string{"headerName"}},
	{Module: "express-http-context", Export: "middleware", Audited: "2.0.1", Direct: true, Effect: libPasses},
	{Module: "express-prom-bundle", Export: "default", Audited: "8.0.0", Effect: libPasses, Reads: libQuery, Refuse: []string{"metricsPath"}, Answers: "/metrics", Note: "answers /metrics itself: not read for a route of that path"},
	{Module: "express-session", Export: "default", Audited: "1.18.2", Effect: libPasses, Reads: libCookie},
	{Module: "cookie-session", Export: "default", Audited: "2.1.1", Effect: libPasses, Reads: libCookie},
	{Module: "connect-flash", Export: "default", Audited: "0.1.1", Effect: libPasses},
	{Module: "passport", Export: "initialize", Audited: "0.7.0", Effect: libPasses},
	{Module: "passport", Export: "session", Audited: "0.7.0", Effect: libPasses, Reads: libCookie},
	{Module: "passport", Export: "authenticate", Audited: "0.7.0", Effect: libAnswers, Reads: libAll, Callback: true, OptionsAt: 1, Ends: []string{"successRedirect", "successReturnToOrRedirect"}, Note: "the statuses it answers with depend on the strategy"},
	{Module: "express-jwt", Export: "expressjwt", Audited: "8.5.1", Effect: libPasses, Reads: libAll, Note: "passes a 401 error on for a missing or refused token"},
	{Module: "express-oauth2-jwt-bearer", Export: "auth", Audited: "1.6.1", Effect: libPasses, Reads: libAll, Note: "passes a 401 or 400 error on for a missing or refused token"},
	{Module: "express-basic-auth", Export: "default", Audited: "1.2.1", Effect: libAnswers, Statuses: []string{"401"}, Reads: libHeader},
	{Module: "express-rate-limit", Export: "default", Audited: "8.2.1", Effect: libAnswers, Statuses: []string{"429"}, StatusOption: "statusCode", Reads: libHeader, Options: []string{"skip", "keyGenerator", "limit", "max", "message"}, Refuse: []string{"handler"}},
	{Module: "express-rate-limit", Export: "rateLimit", Audited: "8.2.1", Effect: libAnswers, Statuses: []string{"429"}, StatusOption: "statusCode", Reads: libHeader, Options: []string{"skip", "keyGenerator", "limit", "max", "message"}, Refuse: []string{"handler"}},
	{Module: "express-slow-down", Export: "default", Audited: "3.0.1", Effect: libPasses, Reads: libHeader, Options: []string{"skip", "keyGenerator", "delayAfter", "delayMs", "maxDelayMs"}},
	{Module: "express-slow-down", Export: "slowDown", Audited: "3.0.1", Effect: libPasses, Reads: libHeader, Options: []string{"skip", "keyGenerator", "delayAfter", "delayMs", "maxDelayMs"}},
	{Module: "connect-timeout", Export: "default", Audited: "1.9.1", Effect: libPasses, Note: "passes a 503 error on when the time is over"},
	{Module: "csurf", Export: "default", Audited: "1.11.0", Effect: libPasses, Reads: libAll, Note: "passes a 403 error on for a missing token"},
	{Module: "hpp", Export: "default", Audited: "0.2.3", Effect: libPasses, Reads: libAll},
	{Module: "express-mongo-sanitize", Export: "default", Audited: "2.2.0", Effect: libPasses, Reads: libAll, Express4: true, Note: "throws under Express 5, whose req.query has no setter"},
	{Module: "multer", Export: "().single", Audited: "2.0.2", Effect: libPasses, Reads: []string{routeshape.SectionHeader, routeshape.SectionBody}},
	{Module: "multer", Export: "().array", Audited: "2.0.2", Effect: libPasses, Reads: []string{routeshape.SectionHeader, routeshape.SectionBody}},
	{Module: "multer", Export: "().fields", Audited: "2.0.2", Effect: libPasses, Reads: []string{routeshape.SectionHeader, routeshape.SectionBody}},
	{Module: "multer", Export: "().none", Audited: "2.0.2", Effect: libPasses, Reads: []string{routeshape.SectionHeader, routeshape.SectionBody}},
	{Module: "multer", Export: "().any", Audited: "2.0.2", Effect: libPasses, Reads: []string{routeshape.SectionHeader, routeshape.SectionBody}},
	{Module: "nocache", Export: "default", Audited: "4.0.0", Effect: libPasses},
	{Module: "request-ip", Export: "mw", Audited: "3.3.0", Effect: libPasses, Reads: libHeader},
	{Module: "express-useragent", Export: "express", Audited: "1.0.15", Effect: libPasses, Reads: libHeader},
	{Module: "express", Export: "static", Audited: "4.21.1, 5.1.0", Effect: libAnswers, Reads: []string{routeshape.SectionQuery, routeshape.SectionHeader}, Note: "answers when a file matches the path"},
	{Module: "serve-static", Export: "default", Audited: "1.16.2", Effect: libAnswers, Reads: []string{routeshape.SectionQuery, routeshape.SectionHeader}, Note: "answers when a file matches the path"},
	{Module: "serve-favicon", Export: "default", Audited: "2.5.1", Effect: libPasses, Answers: "/favicon.ico", Note: "answers /favicon.ico itself: not read for a route of that path"},
	{Module: "method-override", Export: "default", Audited: "3.0.0", Effect: libUnread, Note: "changes the request's method"},
}

// libraryUse is a library middleware as one registration uses it: why is
// not empty when the handler's response may not be as written.
type libraryUse struct {
	row      *MiddlewareLibrary
	why      string
	statuses []string
	// ends says that this use never passes a request on.
	ends bool
}

// library matches a middleware expression with the table; nil when it is
// no library of it. b reads the functions given as options.
func (l *shapeLinker) library(file string, scope int, e facts.RouteExpr, b *shapeBuilder) *libraryUse {
	f, s, d := l.derefAll(file, scope, e, 0)
	module, export, direct := "", "", false
	switch {
	case d.Kind == "call_expression" && d.Object != nil:
		if v := l.resolve(f, s, *d.Object); v.kind == "import" {
			module, export = v.file, strings.TrimPrefix(v.name, "default.")
			break
		}
		if d.Object.Kind != "member_expression" || d.Object.Object == nil {
			return nil
		}
		// A method of what the module's call returned
		// (`const upload = multer(...)`, `upload.single('file')`).
		of, os, o := l.derefAll(f, s, *d.Object.Object, 0)
		if o.Kind != "call_expression" || o.Object == nil {
			return nil
		}
		v := l.resolve(of, os, *o.Object)
		if v.kind != "import" || strings.TrimPrefix(v.name, "default.") != "default" {
			return nil
		}
		module, export = v.file, "()."+d.Object.Name
	case d.Kind == "identifier" || d.Kind == "member_expression":
		v := l.resolve(f, s, d)
		if v.kind != "import" {
			return nil
		}
		module, export, direct = v.file, strings.TrimPrefix(v.name, "default."), true
	default:
		return nil
	}
	for i := range MiddlewareLibraries {
		row := &MiddlewareLibraries[i]
		if row.Module != module || row.Export != export || row.Direct != direct {
			continue
		}
		use := &libraryUse{row: row, statuses: row.Statuses}
		if row.Effect == libUnread {
			use.why = row.Note
			return use
		}
		if row.Express4 && l.r.expressMajor(b.info.node.File) != 4 {
			use.why = "is read under Express 4 only"
			return use
		}
		if row.Answers != "" && b.answersPath(row.Answers) {
			use.why = "answers this path itself"
			return use
		}
		if !direct {
			b.libraryOptions(use, f, s, d.Args)
		}
		return use
	}
	return nil
}

// answersPath reports whether a composed path of the route may end in p:
// a library mounted on a router compares the path below its mount.
func (b *shapeBuilder) answersPath(p string) bool {
	for _, t := range b.templates {
		segs := segments(strings.NewReplacer("{*", "*", "{", ":", "}", "").Replace(t))
		for i := range segs {
			if !routeDisjoint(strings.Join(segs[i:], "/"), p) {
				return true
			}
		}
	}
	return false
}

// libraryOptions checks the options of a library's call.
func (b *shapeBuilder) libraryOptions(use *libraryUse, file string, scope int, args []facts.RouteExpr) {
	row := use.row
	if row.Callback && len(args) > 1 {
		switch last := args[len(args)-1]; last.Kind {
		case "object", "literal":
		default:
			_, _, d := b.l.derefAll(file, scope, last, 0)
			if d.Kind != "object" {
				use.why = "may call a function instead of answering"
				return
			}
		}
	}
	if len(row.Options) == 0 && len(row.Refuse) == 0 && len(row.Ends) == 0 && row.StatusOption == "" || len(args) <= row.OptionsAt {
		return
	}
	f, s, d := b.l.derefAll(file, scope, args[row.OptionsAt], 0)
	check := func(e facts.RouteExpr) {
		f, s, d := b.l.derefAll(f, s, e, 0)
		switch d.Kind {
		case "literal", "number", "true", "false", "object", "string", "template_string":
			return
		}
		ref, why := b.function(f, s, d, "<option>", 1)
		if why == "" {
			var e effect
			if b.leaves(ref, 1, -1, 0, &e); len(e.changes) > 0 || len(e.outside) > 0 {
				why = "may change the response"
			}
		} else if d.Kind == "identifier" || d.Kind == "member_expression" || d.Kind == "binary_expression" || d.Kind == "call_expression" {
			// A value not read, such as a number from the environment, is
			// no function given in the code: a function would be proven.
			why = ""
			if _, _, o := b.l.derefAll(f, s, d, 0); o.Kind == "identifier" {
				if v := b.l.resolve(f, s, o); v.kind == "import" || v.kind == "function" {
					why = "takes an option not read"
				}
			}
		}
		if why != "" && use.why == "" {
			use.why = "takes an option that " + why
		}
	}
	if exContains(row.Options, "") && d.Kind != "object" {
		check(d)
		return
	}
	if row.Callback && (d.Kind == "arrow_function" || d.Kind == "function_expression") {
		return // a function in place of the options, read above
	}
	if d.Kind != "object" || d.Spread() {
		use.why, use.statuses = "takes options not read", nil
		return
	}
	props := d.Properties()
	for _, name := range row.Ends {
		if _, ok := props[name]; ok {
			use.ends = true
			if row.Statuses == nil {
				use.statuses = []string{"302"}
			}
			return
		}
	}
	for _, name := range row.Refuse {
		if _, ok := props[name]; ok {
			use.why, use.statuses = "takes the option "+name, nil
			return
		}
	}
	for _, name := range row.Options {
		if v, ok := props[name]; ok {
			check(v)
		}
	}
	if v, ok := props[row.StatusOption]; ok && row.StatusOption != "" {
		_, _, n := b.l.derefAll(f, s, v, 0)
		use.statuses = nil
		if n.Kind == "number" && statusPattern(n.Text) {
			use.statuses = []string{n.Text}
		}
	}
}
