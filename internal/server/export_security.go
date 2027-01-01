package server

import (
	"cmp"
	"net/url"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/export"
	"github.com/graphvein/graphvein/internal/extract/deploy"
	"github.com/graphvein/graphvein/internal/extract/secretplaces"
)

// This file makes the security workbook (rows XL-10 and XL-20 to XL-23 of
// docs/contract/claims/export.md): the login checks, the places of passwords
// and tokens, the outside systems, the published ports and the routes without a
// caller.

// openedWords say where a port is opened.
var openedWords = map[string]string{deploy.EveryAddress: "every address of the machine", deploy.ThisMachine: "this machine only", deploy.AddressNotKnown: "not known", deploy.MachineNetwork: "the machine's network"}

// groupWords say what kind of file an entry stands in.
var groupWords = map[string]string{secretplaces.GroupCode: "code", secretplaces.GroupDeployment: "deployment file", secretplaces.GroupCI: "CI workflow",
	secretplaces.GroupExample: "example", secretplaces.GroupDocumentation: "documentation", secretplaces.GroupTest: "test"}

var formWords = map[string]string{secretplaces.PrivateKey: "private key", secretplaces.Address: "address with a password", secretplaces.FixedValue: "fixed value"}

func (b *bookBuilder) security() error {
	q := url.Values{}
	if b.req.Tests {
		q.Set("tests", "true")
	}
	o, err := view[securityResponse](b, computeSecurity, q)
	if err != nil {
		return err
	}
	if !o.Known {
		// An empty table would read as "none seen".
		return &apiError{409, "not_known", "this index does not hold these facts; run an index, then export"}
	}
	b.noProof = noOpenProof + " In the same way, a password, a port or a call to an outside system that is not listed is not proven to be absent."
	if err := b.loginSheet(); err != nil {
		return err
	}
	login := len(b.sheets) > 0
	for _, k := range o.Kinds {
		switch k.Kind {
		case "passwords":
			b.passwordSheet(k)
		case outsideKind:
			b.outsideSheet(k)
		case "ports":
			b.portSheet(k)
		case uncalledKind:
			b.uncalledSheet(k)
		}
	}
	if len(b.sheets) == 0 {
		return badRequest("rows must name login_checks, passwords, outside_systems, ports or uncalled_routes")
	}
	if login {
		return b.unread(b.scope(), unreadRoutes, unreadFileCauses)
	}
	return b.unread(b.scope(), unreadFileCauses)
}

// noteTexts are the explanations of a row, which speak of one.
func noteTexts(k securityKind, ids []string) string {
	var out []string
	for _, n := range k.Notes {
		for _, id := range ids {
			if id == n.ID {
				out = append(out, cmp.Or(n.one, n.Text))
			}
		}
	}
	return strings.Join(out, " ")
}

// leftOutOfKind says which files a kind did not read to the end.
func (b *bookBuilder) leftOutOfKind(k securityKind, sheet string) {
	for _, l := range k.Read.LeftOut {
		if l.Cause == leftSDKs {
			// notReadSheets names them for the whole workbook.
			continue
		}
		b.notRead = append(b.notRead, aboutRow{"What was not read", sheet, l.Text, l.Count})
	}
}

// testsLeftOut says that a sheet leaves the entries of tests out.
func (b *bookBuilder) testsLeftOut(k securityKind) string {
	if n := k.Groups[secretplaces.GroupTest]; n > 0 && !b.req.Tests {
		return " " + countOf(n, "more stands in a test and is", "more stand in tests and are") + " not listed."
	}
	return ""
}

func passwordNote(n int) string {
	switch n {
	case 0:
		return ""
	case 1:
		return "This file lists where 1 password or token stands. It does not contain its value."
	}
	return "This file lists where " + strconv.Itoa(n) + " passwords and tokens stand. It does not contain their values."
}

func (b *bookBuilder) passwordSheet(k securityKind) {
	keep := b.keep("passwords")
	if keep == nil {
		return
	}
	s := export.Sheet{Key: "passwords", Title: "Passwords and tokens", Columns: []export.Column{
		{Key: "what", Title: "What"},
		{Key: "name", Title: "Name", Exact: true},
		{Key: "stands_in", Title: "Stands in"},
		{Key: "file", Title: "File", Exact: true},
		{Key: "line", Title: "Line", Number: true},
		{Key: "used_when_not_set", Title: "Used when this variable is not set", Exact: true, Optional: true},
		{Key: "remarks", Title: "Remarks", Wrap: true},
		{Key: "confidence", Title: "Confidence", Number: true},
		{Key: "assumptions", Title: "Rests on assumption"},
	}}
	assumed := map[string]string{}
	for _, a := range k.Assumptions {
		assumed[a.ID] = a.Text
	}
	rows, _ := k.Rows.([]passwordRow)
	for _, r := range rows {
		if !keep(r.Key) {
			continue
		}
		what := formWords[r.Form]
		if r.Form == secretplaces.ServiceToken {
			what = r.Service
		}
		s.Rows = append(s.Rows, []any{what, r.Name, groupWords[r.Group], r.File, lineCell(r.Line), r.Setting, noteTexts(k, r.Notes), r.Confidence, b.assumed.of([]string{assumed[r.Assumption]})})
	}
	b.note = passwordNote(len(s.Rows))
	b.value(len(s.Rows) > 0, "Confidence", "How sure Graphvein is, from 0 to 1. The column “Rests on assumption” names what has to be true.")
	b.leftOutOfKind(k, s.Title)
	b.add(s, "Places in the files where a password, a token or a private key is written. The values are not in this file, and whether one is in use is not known."+b.testsLeftOut(k))
}

func (b *bookBuilder) portSheet(k securityKind) {
	keep := b.keep("ports")
	if keep == nil {
		return
	}
	s := export.Sheet{Key: "ports", Title: "Published ports", Columns: []export.Column{
		{Key: "service", Title: "Service"},
		{Key: "published_port", Title: "Port on the machine"},
		{Key: "container_port", Title: "Port in the container"},
		{Key: "protocol", Title: "Protocol"},
		{Key: "opened_on", Title: "Opened on"},
		{Key: "database", Title: "Database"},
		{Key: "image", Title: "Image", Exact: true},
		{Key: "stands_in", Title: "Stands in"},
		{Key: "file", Title: "File", Exact: true},
		{Key: "line", Title: "Line", Number: true},
		{Key: "variables", Title: "Variables that decide", Exact: true, Optional: true},
		{Key: "remarks", Title: "Remarks", Wrap: true},
	}}
	port := func(p string) string {
		if p == "" {
			return "not known"
		}
		return p
	}
	rows, _ := k.Rows.([]portRow)
	for _, r := range rows {
		if !keep(r.Key) {
			continue
		}
		opened, published, target := openedWords[r.Opened], port(r.Published), port(r.Target)
		switch {
		case r.Opened == deploy.NamedAddress:
			opened = r.Address
		case r.Opened == deploy.MachineNetwork:
			published, target = "every port it opens", ""
		}
		if r.Chosen {
			published = "chosen by Docker"
		}
		image := r.Image
		switch {
		case r.ImageFile != "":
			image += " (named in " + r.ImageFile + ")"
		case image == "" && r.Built:
			image = "built from this project"
		}
		var variables []string
		for _, v := range r.Defaults {
			variables = append(variables, v+" (default used)")
		}
		for _, v := range r.Unset {
			variables = append(variables, v+" (no default)")
		}
		s.Rows = append(s.Rows, []any{r.Service, published, target, r.Protocol, opened, r.Database, image, groupWords[r.Group], r.File, lineCell(r.Line), strings.Join(variables, "; "), noteTexts(k, r.Notes)})
	}
	b.leftOutOfKind(k, s.Title)
	b.add(s, "Ports that the project's Docker Compose files open on the machine. Each file is read by itself: another file, a setting or a firewall can change what is open."+b.testsLeftOut(k))
}

// encryptionWords say what the scheme of a call's address says.
var encryptionWords = map[string]string{encrypted: "encrypted", notEncrypted: "not encrypted", encryptionNotKnown: "not known"}

// outsideSheet has one row per call to an outside system, then the calls whose
// address is not known.
func (b *bookBuilder) outsideSheet(k securityKind) {
	keep := b.keep(outsideKind)
	if keep == nil {
		return
	}
	keepCall := b.keep("calls_not_known")
	if keepCall == nil {
		keepCall = func(string) bool { return false }
	}
	s := export.Sheet{Key: outsideKind, Title: "Outside systems", Columns: []export.Column{
		{Key: "system", Title: "System", Exact: true},
		{Key: "encryption", Title: "Encryption"},
		{Key: "address", Title: "Address", Exact: true},
		{Key: "call", Title: "Call", Exact: true},
		{Key: "stands_in", Title: "Stands in"},
		{Key: "file", Title: "File", Exact: true},
		{Key: "line", Title: "Line", Number: true},
		{Key: "routes", Title: "Routes that lead to the system", Exact: true, Wrap: true},
		{Key: "variable_set_in", Title: "Value of the variable stands in", Exact: true, Optional: true},
		{Key: "confidence", Title: "Confidence", Number: true},
		{Key: "assumptions", Title: "Rests on assumption"},
	}}
	assumed := map[string]string{}
	for _, a := range k.Assumptions {
		assumed[a.ID] = a.Text
	}
	name := func(method, path, class, base string) string {
		if class != "" && path == "" {
			return "class " + class + " through " + base
		}
		return strings.TrimSpace(method + " " + path)
	}
	rows, _ := k.Rows.([]outsideRow)
	for _, r := range rows {
		if !keep(r.Key) {
			continue
		}
		var routes []string
		for _, x := range r.Routes {
			routes = append(routes, strings.TrimSpace(x.Method+" "+x.Path))
		}
		switch {
		case len(routes) == 0 && r.RoutesKnown:
			routes = []string{"none seen"}
		case !r.RoutesKnown:
			routes = append(routes, "others not known")
			if len(routes) == 1 {
				routes = []string{"not known"}
			}
		}
		for _, p := range r.Places {
			var confidence any = 1.0
			rests := ""
			if p.securityInferred != nil {
				confidence, rests = p.Confidence, b.assumed.of([]string{assumptionOfPlace(p, assumed)})
			}
			s.Rows = append(s.Rows, []any{r.Host, encryptionWords[p.Encryption], p.Origin, name(p.Method, p.Path, p.Class, p.Base), groupWords[r.Group], p.File, lineCell(p.Line), strings.Join(routes, "; "), p.From, confidence, rests})
		}
	}
	for _, c := range k.CallsNotKnown {
		if keepCall(c.Key) {
			s.Rows = append(s.Rows, []any{"not known", "not known", "", name(c.Method, c.Path, c.Class, c.Base), groupWords[c.Group], c.File, lineCell(c.Line), "", "", nil, ""})
		}
	}
	b.value(len(s.Rows) > 0, "Encryption", "“encrypted” is an address with https or wss, “not encrypted” one with http or ws. Whether the system answers with a valid certificate is not checked.")
	b.value(k.NotKnown > 0, "System: not known", "The address of the call could not be read, for example because it is a setting or put together in several places.")
	b.leftOutOfKind(k, s.Title)
	b.add(s, "Public addresses that the code calls, one row per call. "+k.About+b.testsLeftOut(k))
}

// assumptionOfPlace is the text a call rests on; those that the list of the kind
// does not hold belong to a row that is a fact by another call.
func assumptionOfPlace(p outsidePlace, assumed map[string]string) string {
	if t := assumed[p.Assumption]; t != "" {
		return t
	}
	for _, a := range outsideAssumptions {
		if a.ID == p.Assumption {
			return a.Text
		}
	}
	return ""
}

func (b *bookBuilder) uncalledSheet(k securityKind) {
	keep := b.keep(uncalledKind)
	if keep == nil {
		return
	}
	s := export.Sheet{Key: uncalledKind, Title: "Routes without a caller", Columns: []export.Column{
		{Key: "method", Title: "Method"},
		{Key: "path", Title: "Path", Exact: true},
		{Key: "callers", Title: "Callers"},
		{Key: "remarks", Title: "Remarks", Wrap: true},
		{Key: "file", Title: "File", Exact: true},
		{Key: "line", Title: "Line", Number: true},
	}}
	rows, _ := k.Rows.([]uncalledRow)
	for _, r := range rows {
		if !keep(r.Key) {
			continue
		}
		callers := "not known"
		if r.Known {
			callers = "none found"
		}
		s.Rows = append(s.Rows, []any{r.Method, r.Path, callers, noteTexts(k, r.Notes), r.File, lineCell(r.Line)})
	}
	b.value(k.Count > 0, "Callers: none found", "No call to the route was found in the code that Graphvein reads. Other programs may call it, so it is no proof that the route is unused.")
	b.value(k.NotKnown > 0, "Callers: not known", "No call is linked to the route, and something that may call it could not be read. The column “Remarks” says what.")
	b.add(s, "Routes for which no caller is linked. "+k.About)
}
