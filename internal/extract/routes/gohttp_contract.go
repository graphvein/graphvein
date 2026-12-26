package routes

// Go route claim contract (task T023, ADR 0076; docs/extract/routes.md,
// section "Go"). Every claim the Go route linker (gohttp.go) makes comes
// from exactly one row of GoContract; every other form goes to the
// single default branch D and is counted per file in the go_routes_unread
// diagnostic. TestGoRoutesContract keeps this table, the task file's
// table and the docs table 1:1.

// Go contract row sides: what a row's branch does.
const (
	// goSideClaim rows have a claim branch tagged with the row id.
	goSideClaim = "claim"
	// goSideNone rows have no branch: GR-V names the assumptions.
	goSideNone = "none"
	// goSideDefault is D, the single default branch.
	goSideDefault = "default"
)

// goRow is one row of the Go route claim contract. Unit is the implementation step
// that implements the row's branch (GR2: recognition, objects,
// registrations, patterns and handlers; GR3: composition; GR4: serving
// positions; GR5: path-preserving wrappers; GR6: generated servers; GR7:
// forwarding closures and the ServeMux -> chi hop); the contract
// test checks that the fixture reaches every row of the steps implemented
// so far.
type goRow struct {
	ID   string
	Side string
	Unit string
	// Forms lists the forms of a row that names several; the branch tags
	// "<row>/<form>" and the fixture must reach every form.
	Forms []string
}

// goContract is the claim contract in the docs' order: 58 rows plus D
// (GR-K4, the zero-value ServeMux, was added by step GR2, GR-C6, the
// serving positions, by step GR4, GR-O7, path-preserving wrappers, by
// step GR5, GR-G1, oapi-codegen generated servers, by step GR6, and GR-O8,
// GR-O9 and GR-C7, forwarding closures, methods of a call result and the
// ServeMux -> chi hop, by step GR7, as reported contract changes; the
// GE-* and GM-* rows, echo v4 and gorilla/mux, by task T098, ADR 0101, and
// GE-C3, echo Pre middleware, by task T108).
var goContract = []goRow{
	{ID: "GR-K1", Side: goSideClaim, Unit: "GR2"},
	{ID: "GR-K2", Side: goSideClaim, Unit: "GR2", Forms: []string{"`http.NewServeMux()`", "`chi.NewRouter()`", "`chi.NewMux()`", "`gin.New()`", "`gin.Default()`", "`http.Handle`", "`http.HandleFunc`", "`http.DefaultServeMux`"}},
	{ID: "GR-K3", Side: goSideClaim, Unit: "GR2", Forms: []string{"`:=`", "`=`", "`var x = e`", "`var x T = e`"}},
	{ID: "GR-K4", Side: goSideClaim, Unit: "GR2", Forms: []string{"`var m http.ServeMux`", "`m := http.ServeMux{}`", "`&http.ServeMux{}`", "`new(http.ServeMux)`"}},
	{ID: "GR-O1", Side: goSideClaim, Unit: "GR2", Forms: []string{"`r.Route(p, f)`", "`r.Group(f)`"}},
	{ID: "GR-O2", Side: goSideClaim, Unit: "GR2"},
	{ID: "GR-O3", Side: goSideClaim, Unit: "GR2", Forms: []string{"`g.Group(p, mw...)`", "`g.Use(mw...)`"}},
	{ID: "GR-O4", Side: goSideClaim, Unit: "GR2"},
	{ID: "GR-O5", Side: goSideClaim, Unit: "GR2", Forms: []string{"error path", "one router per run"}},
	{ID: "GR-O6", Side: goSideClaim, Unit: "GR2", Forms: []string{"`x.ServeHTTP`", "`http.Handler(x)`"}},
	{ID: "GR-O7", Side: goSideClaim, Unit: "GR5", Forms: []string{"`f(x)`", "`pkg.F(x)`", "`v.M(x)`"}},
	{ID: "GR-O8", Side: goSideClaim, Unit: "GR7"},
	{ID: "GR-O9", Side: goSideClaim, Unit: "GR7"},
	{ID: "GR-R1", Side: goSideClaim, Unit: "GR2"},
	{ID: "GR-R2", Side: goSideClaim, Unit: "GR2", Forms: []string{"`Get/Post/Put/Patch/Delete/Head/Options/Connect/Trace(p, h)`", "`Handle(p, h)`", "`Method(m, p, h)`"}},
	{ID: "GR-R3", Side: goSideClaim, Unit: "GR2", Forms: []string{"`GET/POST/PUT/PATCH/DELETE/HEAD/OPTIONS(p, h...)`", "`Any(p, h...)`", "`Handle(m, p, h...)`", "`Match(ms, p, h...)`"}},
	{ID: "GR-R4", Side: goSideClaim, Unit: "GR2", Forms: []string{"`Static(p, dir)`", "`StaticFS(p, fs)`", "`StaticFile(p, file)`", "`StaticFileFS(p, file, fs)`"}},
	{ID: "GR-P1", Side: goSideClaim, Unit: "GR2", Forms: []string{"string literal", "constant", "`+`"}},
	{ID: "GR-P3", Side: goSideClaim, Unit: "T126", Forms: []string{"`go.work`", "`replace`", "`required version`"}},
	{ID: "GR-P2", Side: goSideClaim, Unit: "GR2"},
	{ID: "GR-C1", Side: goSideClaim, Unit: "GR3"},
	{ID: "GR-C2", Side: goSideClaim, Unit: "GR3"},
	{ID: "GR-C3", Side: goSideClaim, Unit: "GR3"},
	{ID: "GR-C4", Side: goSideClaim, Unit: "GR3"},
	{ID: "GR-C5", Side: goSideClaim, Unit: "GR3"},
	{ID: "GR-C6", Side: goSideClaim, Unit: "GR4", Forms: []string{"`http.StripPrefix(p, x)`", "wrapper call", "`srv.Handler = h`"}},
	{ID: "GR-C7", Side: goSideClaim, Unit: "GR7", Forms: []string{"`m.Handle(\"/\", x)`", "forwarding closure", "gin engine", "DefaultServeMux"}},
	{ID: "GR-H1", Side: goSideClaim, Unit: "GR2"},
	{ID: "GR-H2", Side: goSideClaim, Unit: "GR2", Forms: []string{"receiver or parameter", "`var` with a type", "composite literal", "call of a module function"}},
	{ID: "GR-H3", Side: goSideClaim, Unit: "GR2"},
	{ID: "GR-H4", Side: goSideClaim, Unit: "GR2"},
	{ID: "GR-H5", Side: goSideClaim, Unit: "GR2"},
	{ID: "GR-H6", Side: goSideClaim, Unit: "GR2"},
	{ID: "GR-G1", Side: goSideClaim, Unit: "GR6", Forms: []string{"chi server", "gin server", "net/http server", "`Handler(si)`", "`HandlerFromMux(si, r)`", "`HandlerWithOptions(si, o)`", "implementing method"}},
	{ID: "GE-K1", Side: goSideClaim, Unit: "T098"},
	{ID: "GE-K2", Side: goSideClaim, Unit: "T098"},
	{ID: "GE-O1", Side: goSideClaim, Unit: "T098"},
	{ID: "GE-O2", Side: goSideClaim, Unit: "T098"},
	{ID: "GE-R1", Side: goSideClaim, Unit: "T098", Forms: []string{"`GET/POST/PUT/PATCH/DELETE/HEAD/OPTIONS/CONNECT/TRACE(p, h, mw...)`", "`Any(p, h, mw...)`", "`Add(m, p, h, mw...)`", "`Match(ms, p, h, mw...)`"}},
	{ID: "GE-R2", Side: goSideClaim, Unit: "T098", Forms: []string{"`File(p, file, mw...)`", "`FileFS(p, file, fs, mw...)`"}},
	{ID: "GE-P1", Side: goSideClaim, Unit: "T098"},
	{ID: "GE-C1", Side: goSideClaim, Unit: "T098"},
	{ID: "GE-C2", Side: goSideClaim, Unit: "T098"},
	{ID: "GE-C3", Side: goSideClaim, Unit: "T108"},
	{ID: "GM-K1", Side: goSideClaim, Unit: "T098"},
	{ID: "GM-K2", Side: goSideClaim, Unit: "T098", Forms: []string{"`mux.NewRouter()`", "`r.StrictSlash(b)`", "`r.UseEncodedPath()`", "`r.SkipClean(b)`"}},
	{ID: "GM-O1", Side: goSideClaim, Unit: "T098"},
	{ID: "GM-O2", Side: goSideClaim, Unit: "T098"},
	{ID: "GM-R1", Side: goSideClaim, Unit: "T098", Forms: []string{"`r.HandleFunc(p, f)`", "`r.Handle(p, h)`", "`r.Path(p)`", "`.Methods(ms...)`"}},
	{ID: "GM-R2", Side: goSideClaim, Unit: "T098"},
	{ID: "GM-R3", Side: goSideClaim, Unit: "T126"},
	{ID: "GM-P1", Side: goSideClaim, Unit: "T098"},
	{ID: "GM-C1", Side: goSideClaim, Unit: "T098"},
	{ID: "GM-C2", Side: goSideClaim, Unit: "T098", Forms: []string{"call order"}},
	{ID: "GR-F1", Side: goSideClaim, Unit: "T126"},
	{ID: "GR-F2", Side: goSideClaim, Unit: "T126"},
	{ID: "GR-F3", Side: goSideClaim, Unit: "T126"},
	{ID: "GR-V", Side: goSideNone},
	{ID: "D", Side: goSideDefault, Unit: "GR2"},
}

// goUnreadForms are the counted forms of D, in the docs' order, with the
// unit that counts them.
var goUnreadForms = []struct{ Form, Unit string }{
	{"dot_import", "GR2"},
	{"unsupported_module", "GR2"},
	{"legacy_mux_patterns", "GR2"},
	{"receiver_unproven", "GR2"},
	{"callback_unread", "GR2"},
	{"param_rebound", "GR2"},
	{"factory_method_chain", "GR2"},
	{"invalid_pattern", "GR2"},
	{"dynamic_method", "GR2"},
	{"dynamic_pattern", "GR2"},
	{"regexp_param", "GR2"},
	{"mount_unproven_handler", "GR3"},
	{"wrapped_router", "GR2"},
	{"escaped_router", "GR2"},
	{"host_router", "T098"},
	{"not_found_route", "T098"},
	{"static_unread", "T098"},
	{"param_in_segment", "T098"},
	{"unclean_path", "T098"},
	{"route_replaced", "T098"},
	{"matcher_condition", "T098"},
	{"prefix_partial", "T098"},
	{"route_shadowed", "T098"},
	// Precision fixes of the T098 review (task T108).
	{"route_bound", "T108"},
	{"path_middleware", "T108"},
}

// Go route D forms (goUnreadForms).
const (
	goDotImport          = "dot_import"
	goUnsupportedModule  = "unsupported_module"
	goLegacyMuxPatterns  = "legacy_mux_patterns"
	goReceiverUnproven   = "receiver_unproven"
	goCallbackUnread     = "callback_unread"
	goParamRebound       = "param_rebound"
	goFactoryMethodChain = "factory_method_chain"
	goInvalidPattern     = "invalid_pattern"
	goDynamicMethod      = "dynamic_method"
	goDynamicPattern     = "dynamic_pattern"
	goRegexpParam        = "regexp_param"
	goMountUnproven      = "mount_unproven_handler"
	goEscapedRouter      = "escaped_router"
	goWrappedRouter      = "wrapped_router"
	// echo and gorilla/mux (task T098).
	goHostRouter       = "host_router"
	goNotFoundRoute    = "not_found_route"
	goStaticUnread     = "static_unread"
	goParamInSegment   = "param_in_segment"
	goUncleanPath      = "unclean_path"
	goRouteReplaced    = "route_replaced"
	goMatcherCondition = "matcher_condition"
	goPrefixPartial    = "prefix_partial"
	goRouteShadowed    = "route_shadowed"
	// Precision fixes (task T108).
	goRouteBound     = "route_bound"
	goPathMiddleware = "path_middleware"
)
