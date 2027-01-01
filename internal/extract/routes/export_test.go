package routes

// SetAuthTag installs the claim-branch hook for the external tests, which
// index the fixture through internal/index (an import cycle for an
// in-package test).
func SetAuthTag(f func(row string)) { authTag = f }

// SetExpressPathTag installs the Express path claim hook (T028) for the
// external tests.
func SetExpressPathTag(f func(row string)) { expressPathTag = f }

// SetShapeTag installs the route shape claim hook of the Express (T029
// SH-E) and FastAPI (T029 SH-F) shape rows for the external tests.
func SetShapeTag(f func(row string)) { shapeTag = f }

// SecurityShapeRow and SecurityShapeRows expose the route security claim
// table (T029 SH-S) to the external tests.
type SecurityShapeRow = securityShapeRow

var SecurityShapeRows = securityShapeRows

// SetUnknownPrefixTag installs the unknown-prefix claim hook of the
// Express, FastAPI and Axum projection (T033 UP-A2) for the external
// tests.
func SetUnknownPrefixTag(f func(row string)) { unknownPrefixTag = f }

// UnknownPrefixRow, UnknownPrefixRows and UnknownPrefixWebDefaultForms
// expose the unknown-prefix route contract to the external tests.
type UnknownPrefixRow = upRow

var UnknownPrefixRows = unknownPrefixContract

var UnknownPrefixWebDefaultForms = upWebDefaultForms

// SetFactoryTag installs the router-factory claim hook (T083, rows FR-1
// to FR-4) and the factory-start claim hook (T092 Revision 3, rows FS-1
// and FS-2) for the external tests.
func SetFactoryTag(f func(tag string)) { frTagHook, fsTagHook = f, f }

// SetSpringTag installs the Spring MVC claim-branch hook.
func SetSpringTag(f func(tag string)) { springTagHook = f }

// SpringPlace is what the configuration rule (row SM-P4) says about a
// module whose files are sources, for the oracle test: the prefix, the
// reason it is not known, whether the path rests on no assumption, and the
// profiles SM-V7 names with their prefixes.
type SpringPlace struct {
	Prefix, Unknown string
	Fact            bool
	Others          [][2]string
}

func SpringPlaceOf(sources map[string][]byte, version string, extra []string) SpringPlace {
	major := 0
	if version != "" {
		major = int(version[0] - '0')
	}
	for i, e := range extra {
		extra[i] = "X.java\x00" + e
	}
	p := readSpringConfig(".", nil, sources).place(springPlacing{major: major, version: version, extra: extra})
	out := SpringPlace{Prefix: p.prefix, Unknown: p.unknown, Fact: p.unknown == "" && p.file == "" && p.server == "" && len(p.missing) == 0 && len(p.others) == 0}
	for _, o := range p.others {
		out.Others = append(out.Others, [2]string{o.profile, o.prefix})
	}
	return out
}

// SpringFilledTexts are the texts with parts filled in per path.
var SpringFilledTexts = map[string]string{"SM-V1": springContextPathText, "SM-V7": springOtherProfileText, "SM-V8": springServerText, "SM-V9": springImportText}

// SetSpringShapeTag installs the Spring MVC route shape form hook.
func SetSpringShapeTag(f func(form string)) { springShapeTagHook = f }

// SpringShapeRow is one row of the Spring MVC route shape contract.
type SpringShapeRow = springShapeRow

// SpringShapeRows is the contract table.
func SpringShapeRows() []SpringShapeRow { return springShapeRows }

// SetUnlistedTag installs the hook of the rows UR-1 to UR-D.
func SetUnlistedTag(f func(row string)) { unlistedTag = f }
