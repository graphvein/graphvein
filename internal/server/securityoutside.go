package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/access"
	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/clients"
	"github.com/graphvein/graphvein/internal/extract/clientsnotread"
	"github.com/graphvein/graphvein/internal/extract/notread"
	"github.com/graphvein/graphvein/internal/extract/outbound"
	"github.com/graphvein/graphvein/internal/extract/secretplaces"
	"github.com/graphvein/graphvein/internal/query"
	"github.com/graphvein/graphvein/internal/store"
	"github.com/graphvein/graphvein/internal/traverse"
)

// This file is the kind "outside_systems" of the security overview (rows SO-9
// to SO-11, SO-26, SO-27, SV-11 and SV-12): the public hosts the code calls,
// whether their addresses are encrypted, and the calls whose address could not be
// read.

const outsideKind = "outside_systems"

// What the schemes of a host's calls say (row SO-10).
const (
	encrypted          = "encrypted"
	notEncrypted       = "not_encrypted"
	mixedEncryption    = "mixed"
	encryptionNotKnown = "not_known"
)

// outsideRow is one public host with the calls of one group of files.
type outsideRow struct {
	// The row is a fact when a call that decides Encryption is one.
	*securityInferred
	Key   string `json:"key"`
	Row   string `json:"row"`
	Group string `json:"group"`
	// Host is the public host, or for an address that graphvein.yaml only names
	// that name (Declared).
	Host       string `json:"host"`
	Declared   bool   `json:"declared,omitempty"`
	Encryption string `json:"encryption"`
	// NotEncrypted and NotKnown are the calls of that sort among Places.
	NotEncrypted int `json:"not_encrypted_calls,omitempty"`
	NotKnown     int `json:"not_known_calls,omitempty"`
	// File and Line are the first place, one without encryption before others.
	File   string         `json:"file"`
	Line   int            `json:"line"`
	Places []outsidePlace `json:"places"`
	// Routes are the routes that lead to one of the calls (row SV-12);
	// RoutesKnown is false when others may, because their code was not
	// followed.
	Routes      []outsideRoute `json:"routes"`
	RoutesKnown bool           `json:"routes_known"`
	Notes       []string       `json:"notes,omitempty"`
	IDE         *query.IDELink `json:"ide"`
}

// outsidePlace is one call.
type outsidePlace struct {
	*securityInferred
	File string `json:"file"`
	Line int    `json:"line"`
	// Client is the library, Method and Path what the call writes; Path has no
	// query.
	Client string `json:"client,omitempty"`
	Method string `json:"method,omitempty"`
	Path   string `json:"path,omitempty"`
	// Origin is the scheme, host and port, "" when no scheme is known.
	Origin     string `json:"origin,omitempty"`
	Encryption string `json:"encryption"`
	// Why says what an inferred call rests on, with its real names. From is
	// where the value of a variable stands.
	Why  string `json:"why,omitempty"`
	From string `json:"from,omitempty"`
	// Class hands the address to its base class Base (row SO-26).
	Class string `json:"class,omitempty"`
	Base  string `json:"base_class,omitempty"`
	// Node is the class, whose code a view can show.
	Node string `json:"node,omitempty"`
	// ID is the stored call; without one no routes are looked for.
	ID string `json:"id,omitempty"`
	// Source is the id of the file, for a call that is no stored node.
	Source string         `json:"source,omitempty"`
	IDE    *query.IDELink `json:"ide"`
}

type outsideRoute struct {
	ID     string `json:"id"`
	Method string `json:"method"`
	Path   string `json:"path"`
}

// outsideCall is a call whose address is not known (row SO-11).
type outsideCall struct {
	Key    string         `json:"key"`
	Row    string         `json:"row"`
	Group  string         `json:"group"`
	File   string         `json:"file"`
	Line   int            `json:"line"`
	Client string         `json:"client,omitempty"`
	Method string         `json:"method,omitempty"`
	Path   string         `json:"path,omitempty"`
	Helper bool           `json:"helper,omitempty"`
	Class  string         `json:"class,omitempty"`
	Base   string         `json:"base_class,omitempty"`
	Node   string         `json:"node,omitempty"`
	ID     string         `json:"id,omitempty"`
	Source string         `json:"source,omitempty"`
	IDE    *query.IDELink `json:"ide"`
}

// Assumptions of the calls to outside systems, in the order a header shows
// them. None has been judged on its own yet.
const (
	assumeBranch    = "outside.branch"
	assumeVariable  = "outside.variable"
	assumeDeclared  = "outside.declared"
	assumeBaseClass = "outside." + clients.AssumeBaseClass
)

var outsideAssumptions = []securityAssumption{
	{ID: assumeBaseClass, Text: "Graphvein assumes that the base class sends the requests of the class to the address in its super(...) call."},
	{ID: assumeVariable, Text: "The address is the value that the repository gives a variable. Another environment can set another address."},
	{ID: assumeBranch, Text: "The code chooses between several addresses, so a call may go to another one."},
	{ID: assumeDeclared, Text: "The address is stated in graphvein.yaml, not in the code."},
}

// outsideAbout says which calls are never read, whatever the repository holds.
func outsideAbout(languages map[string]bool) string {
	node := ""
	if languages["typescript"] || languages["tsx"] || languages["javascript"] {
		node = " Node.js's http and https modules,"
	}
	return "Not read: commands such as curl, WebSocket connections," + node + " and calls that a library makes by itself, such as a payment provider's."
}

// outsideAddress is what this file reads of one address of a call.
type outsideAddress struct {
	Status       string  `json:"status"`
	Base         string  `json:"base"`
	Expression   string  `json:"base_expression"`
	BaseSetting  string  `json:"base_setting"`
	Origin       string  `json:"origin"`
	Template     *string `json:"template"`
	Conditional  bool    `json:"conditional"`
	ExternalHost string  `json:"external_host"`
	Reason       string  `json:"unplaced_reason"`
	Declared     string  `json:"declared_base"`
	// OwnServer and Loopback say that the call stays on the program's own
	// server or machine, though its address is not read (row SO-28).
	OwnServer bool   `json:"own_server"`
	Loopback  string `json:"authority_host"`
	// Starts are the written starts of the path's parts that are not fully
	// read.
	Starts []struct {
		FromEnd int    `json:"from_end"`
		Start   string `json:"start"`
	} `json:"segment_starts"`
	Identity struct {
		Row     string   `json:"row"`
		Reason  string   `json:"reason"`
		Scheme  string   `json:"scheme"`
		Source  string   `json:"source"`
		Assumes []string `json:"assumes"`
		Texts   []string `json:"assumption_texts"`
	} `json:"service_identity"`
}

type callFacts struct {
	outsideAddress
	Library string           `json:"library"`
	Method  string           `json:"method"`
	Scope   string           `json:"scope"`
	Paths   []outsideAddress `json:"paths"`
}

// readCall reads a client call with one entry per address.
func readCall(n contract.Node) (callFacts, error) {
	var out callFacts
	data, err := json.Marshal(n.Attributes)
	if err == nil {
		err = json.Unmarshal(data, &out)
	}
	if err != nil {
		return out, fmt.Errorf("reading the call %s: %w", n.Identity, err)
	}
	out.Method = clients.WrittenMethod(n)
	if len(out.Paths) == 0 {
		out.Paths = []outsideAddress{out.outsideAddress}
	}
	for i := range out.Paths {
		// What stands on the call holds for each of its addresses.
		e := &out.Paths[i]
		if e.Base == "" && e.Expression == "" {
			e.Expression = out.Expression
		}
		for _, f := range []struct{ to, from *string }{{&e.Status, &out.Status}, {&e.Base, &out.Base}, {&e.BaseSetting, &out.BaseSetting}, {&e.ExternalHost, &out.ExternalHost}, {&e.Reason, &out.Reason}, {&e.Declared, &out.Declared}, {&e.Loopback, &out.Loopback}} {
			if *f.to == "" {
				*f.to = *f.from
			}
		}
		if e.Identity.Row == "" {
			e.Identity = out.Identity
		}
	}
	return out, nil
}

// knownHostReasons are the reasons of an unplaced call whose host is known: it
// is one of this machine, of the repository or a placeholder.
var knownHostReasons = setOf(outbound.ReasonLoopbackHost, outbound.ReasonLocalhostInContainer, outbound.ReasonLocalPortNotUnique, outbound.ReasonPlaceholderHost,
	outbound.ReasonHostNotAService, outbound.ReasonPortMismatch, outbound.ReasonPathDoubleSlash, outbound.ReasonPathDotSegment, outbound.ReasonDeclaredMember,
	outbound.ReasonRelativeURL, outbound.ReasonCallerNotInOneService, outbound.ReasonServiceFolderUnknown, outbound.ReasonGatewayNotRead,
	outbound.ReasonPageServerNotRead, outbound.ReasonPageRequestsChanged)

// shownPath is the path of an address as the code writes it: a part that is
// not fully read keeps its written start (`/bot{token}/sendMessage`).
func (e outsideAddress) shownPath() string {
	if e.Template == nil {
		return ""
	}
	parts := strings.Split(*e.Template, "/")
	for _, s := range e.Starts {
		if i := len(parts) - 1 - s.FromEnd; i > 0 && i < len(parts) && strings.HasPrefix(parts[i], "{") {
			parts[i] = s.Start + parts[i]
		}
	}
	return strings.Join(parts, "/")
}

// ownServerCall decides row SO-28 for one address without a host: the call
// can't leave the program's own server or machine.
func ownServerCall(e outsideAddress) bool {
	if e.OwnServer || outbound.LoopbackHost(e.Loopback) {
		return true
	}
	if e.Template == nil || e.Base != "unresolved" || e.Expression != "page-relative" {
		return false
	}
	// `img/a.png` stays on the page's server. A first part that is not read, or
	// that holds a colon, may be the start of an address.
	first, _, _ := strings.Cut(strings.TrimPrefix(*e.Template, "/"), "/")
	return first != "" && !strings.ContainsAny(first, "{:\\")
}

// addressNotKnown decides row SO-11 for one address without a host.
func addressNotKnown(c callFacts, e outsideAddress, sources bool) bool {
	if ownServerCall(e) {
		return false
	}
	own := e.Template != nil && strings.HasPrefix(*e.Template, "/") && e.Base != "unresolved"
	switch e.Status {
	case "dynamic":
		return !own
	case "generated":
		// A bundle's request without an address is the source's request again.
		return !own && !sources
	case "unplaced":
		return !knownHostReasons[e.Reason]
	case "unmatched", "test_only":
		return e.Base == "unresolved" && e.BaseSetting == ""
	}
	return false
}

// followedHelpers are the request helpers whose call sites are client calls of
// their own: none is said to be missed (rows UC-H1, UC-H2 and UC-H4), and a
// call that was read goes through the helper's function.
func followedHelpers(rd *reader, nodes []contract.Node) (map[string]bool, error) {
	used := map[string]bool{}
	var ids []string
	for _, n := range nodes {
		if f, _ := n.Attributes["wrapper"].(string); f != "" {
			used[f] = true
		}
		if missed, _ := n.Attributes[clientsnotread.HelperAttribute].(string); n.Attributes["status"] == "wrapper" && missed == "" {
			ids = append(ids, n.Identity)
		}
	}
	owners, err := rd.owners(ids)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for id, o := range owners {
		out[id] = o != nil && used[o.ID]
	}
	return out, nil
}

// outsideHost is the public host an address names and what its scheme says
// (rows SO-9 and SO-10). host is "" for any other address; known says that the
// address names a host at all.
func outsideHost(e outsideAddress) (host, origin, encryption string, known bool) {
	if e.Status == "linked" || e.Status == "ambiguous" {
		return "", "", "", true
	}
	scheme := e.Identity.Scheme
	if e.Origin != "" {
		u, err := url.Parse(e.Origin)
		if err != nil || u.Host == "" {
			return "", "", "", true
		}
		host, scheme = strings.ToLower(u.Hostname()), u.Scheme
		origin = "://" + host
		if u.Port() != "" {
			origin += ":" + u.Port()
		}
	}
	if e.ExternalHost != "" {
		host = e.ExternalHost
	}
	if host == "" {
		return "", "", "", false
	}
	if !outbound.PublicHost(host) && e.Declared == "" {
		return "", "", "", true
	}
	if origin == "" {
		origin = "://" + host
	}
	encryption = encryptionOf(scheme)
	if encryption == encryptionNotKnown {
		return host, "", encryption, true
	}
	return host, strings.ToLower(scheme) + origin, encryption, true
}

func encryptionOf(scheme string) string {
	switch strings.ToLower(scheme) {
	case "https", "wss":
		return encrypted
	case "http", "ws":
		return notEncrypted
	}
	return encryptionNotKnown
}

// outsideInferred is the mark of a call that rests on an assumption; nil for an
// address that the code writes out.
func outsideInferred(c callFacts, e outsideAddress, confidence float64) (*securityInferred, string) {
	id := ""
	switch {
	case e.Declared != "" || slices.Contains(e.Identity.Assumes, outbound.AssumeDeclaredExternal) || e.Identity.Row == outbound.RowDeclaredValue:
		id = assumeDeclared
	case e.Identity.Row == outbound.RowExternalResolved:
		id = assumeVariable
	case !e.Conditional && len(e.Identity.Assumes) == 0 || len(c.Paths) < 2 || sameOrigin(c.Paths):
		return nil, ""
	default:
		id = assumeBranch
	}
	if confidence == 0 {
		confidence = clients.BaseClassConfidence
	}
	var texts []string
	for _, t := range e.Identity.Texts {
		texts = append(texts, sentence(t))
	}
	return &securityInferred{Provenance: "inferred", Confidence: confidence, Assumption: id}, strings.Join(texts, " ")
}

// sameOrigin reports a call that goes to one host whichever of its addresses the
// code chooses.
func sameOrigin(paths []outsideAddress) bool {
	return !slices.ContainsFunc(paths, func(e outsideAddress) bool { return e.Origin == "" || e.Origin != paths[0].Origin })
}

// outsideFacts are the outside systems of a repository.
type outsideFacts struct {
	rows  []outsideRow
	calls []outsideCall
	// notRead are the files with requests of clients that are not read, by the
	// client's name; handed those of row SO-27.
	notRead []string
	labels  []string
	handed  []string
	// open are the routes whose calls are not stored.
	open openRoutes
}

// groupClass is the row an entry of a group is put into: code, deployment files
// and CI share one, because the count covers them together.
func groupClass(group string) string {
	if counted(group) {
		return secretplaces.GroupCode
	}
	return group
}

// readOutside collects the calls, one row per host and group.
func readOutside(ctx context.Context, rd *reader, in securityInput) (outsideFacts, error) {
	var out outsideFacts
	nodes, err := rd.nodes(httpTransport.CallKind)
	if err != nil {
		return out, err
	}
	edges, err := rd.s.EdgesOfKind(ctx, rd.repo, outbound.EdgeCallsExternal)
	if err != nil {
		return out, fmt.Errorf("reading the calls to outside systems: %w", err)
	}
	confidence := map[string]float64{}
	for _, e := range edges {
		confidence[e.Source] = e.Confidence
	}
	sources := slices.ContainsFunc(nodes, clientsnotread.SourceCall)
	followed, err := followedHelpers(rd, nodes)
	if err != nil {
		return out, err
	}
	groupOf := func(file, scope string) string {
		switch scope {
		case "test":
			return secretplaces.GroupTest
		case "documentation":
			return secretplaces.GroupDocumentation
		}
		return secretplaces.Group(file, in.tests, in.docs)
	}
	rows := map[string]*outsideRow{}
	var order []string
	add := func(host, group string, declared bool, p outsidePlace) {
		k := groupClass(group) + ":" + host
		r := rows[k]
		if r == nil {
			r = &outsideRow{Key: "SO-9:" + k, Row: "SO-9", Group: groupClass(group), Host: host, Declared: declared, Routes: []outsideRoute{}}
			rows[k] = r
			order = append(order, k)
		}
		// A call that chooses between two paths of one host is one call.
		if !slices.ContainsFunc(r.Places, func(q outsidePlace) bool {
			return p.ID != "" && q.ID == p.ID && q.Origin == p.Origin
		}) {
			r.Places = append(r.Places, p)
		}
	}
	keys := entryKeys{}
	unknown := func(c outsideCall) {
		c.Row, c.Key = "SO-11", keys.of("SO-11", c.File, c.Class, c.Method+" "+c.Path)
		out.calls = append(out.calls, c)
	}
	sort.SliceStable(nodes, func(i, j int) bool {
		a, b := nodes[i], nodes[j]
		return a.File < b.File || a.File == b.File && callLine(a) < callLine(b)
	})
	for _, n := range nodes {
		c, err := readCall(n)
		if err != nil {
			return out, err
		}
		group, open := groupOf(n.File, c.Scope), false
		path := ""
		for _, e := range c.Paths {
			host, origin, encryption, known := outsideHost(e)
			if e.Template != nil {
				path = e.shownPath()
			}
			if !known {
				if c.Status == "wrapper" {
					open = !followed[n.Identity]
				} else {
					open = open || addressNotKnown(c, e, sources)
				}
				continue
			}
			if host == "" {
				continue
			}
			p := outsidePlace{File: n.File, Line: callLine(n), Client: c.Library, Method: c.Method, Path: path, Origin: origin, Encryption: encryption, From: e.Identity.Source, ID: n.Identity}
			p.securityInferred, p.Why = outsideInferred(c, e, confidence[n.Identity])
			add(host, group, e.Declared != "" && !outbound.PublicHost(host), p)
		}
		if open {
			unknown(outsideCall{Group: group, File: n.File, Line: callLine(n), Client: c.Library, Method: c.Method, Path: path, Helper: c.Status == "wrapper", ID: n.Identity})
		}
	}
	labels := map[string]bool{}
	for _, f := range in.files {
		for _, r := range objects(f.Attributes[clientsnotread.Attribute]) {
			client, _ := r["client"].(string)
			scope, _ := r["scope"].(string)
			group, unread := groupOf(f.File, scope), intOf(r["sites_not_listed"]) > 0
			for _, s := range objects(r["sites"]) {
				origin, _ := s["origin"].(string)
				path, _ := s["path"].(string)
				before, _ := s["prefix_unknown"].(bool)
				host, whole, encryption, known := outsideHost(outsideAddress{Origin: origin})
				switch {
				case clientsnotread.ReadsAddress(client) && host != "":
					method, _ := s["method"].(string)
					add(host, group, false, outsidePlace{File: f.File, Line: intOf(s["line"]), Client: clientsnotread.Label(client), Method: method, Path: path, Origin: whole, Encryption: encryption})
				case known && host == "":
					// Its own machine or network.
				case origin == "" && path != "" && !before:
					// A path of its own server.
				default:
					unread = true
				}
			}
			if unread && counted(group) {
				label := clientsnotread.Label(client)
				if library, _ := r["library"].(string); library != "" {
					label = library
				}
				if label == "" {
					label = "another HTTP client"
				}
				labels[label] = true
				out.notRead = append(out.notRead, f.File)
			}
		}
		for _, a := range objects(f.Attributes[clients.BaseClassAttribute]) {
			origin, _ := a["origin"].(string)
			class, _ := a["class"].(string)
			base, _ := a["base"].(string)
			node, _ := a["node"].(string)
			group, line := groupOf(f.File, ""), intOf(a["line"])
			followed, _ := a["followed"].(bool)
			host, whole, encryption, _ := outsideHost(outsideAddress{Origin: origin})
			switch {
			case followed && host != "":
				p := outsidePlace{File: f.File, Line: line, Class: class, Base: base, Node: node, Origin: whole, Encryption: encryption,
					securityInferred: &securityInferred{Provenance: "inferred", Confidence: clients.BaseClassConfidence, Assumption: assumeBaseClass},
					Why:              fmt.Sprintf("Graphvein assumes that %s sends the requests of %s to this address.", base, class)}
				if own, _ := a["call"].(bool); own {
					// One request with an address of its own.
					p.Method, _ = a["method"].(string)
					p.Path, _ = a["path"].(string)
					p.Why = fmt.Sprintf("Graphvein assumes that %s sends this request of %s to the address written in the call.", base, class)
				}
				add(host, group, false, p)
			case followed:
				unknown(outsideCall{Group: group, File: f.File, Line: line, Class: class, Base: base, Node: node})
			case counted(group):
				out.handed = append(out.handed, f.File)
			}
		}
	}
	out.labels = sortedKeys(labels)
	for _, k := range order {
		r := rows[k]
		r.settle()
		out.rows = append(out.rows, *r)
	}
	sort.SliceStable(out.rows, func(i, j int) bool {
		a, b := out.rows[i], out.rows[j]
		if x, y := encryptionOrder(a.Encryption), encryptionOrder(b.Encryption); x != y {
			return x < y
		}
		if x, y := a.securityInferred != nil, b.securityInferred != nil; x != y {
			return y
		}
		return a.Host < b.Host
	})
	return out, nil
}

// encryptionOrder puts what is not encrypted first, then what is not known.
func encryptionOrder(e string) int {
	return slices.Index([]string{notEncrypted, mixedEncryption, encryptionNotKnown, encrypted}, e)
}

func callLine(n contract.Node) int {
	if n.Span == nil {
		return 0
	}
	return n.Span.StartLine
}

// settle gives a row what its calls say together.
func (r *outsideRow) settle() {
	seen := map[string]bool{}
	for _, p := range r.Places {
		seen[p.Encryption] = true
		switch p.Encryption {
		case notEncrypted:
			r.NotEncrypted++
		case encryptionNotKnown:
			r.NotKnown++
		}
	}
	switch {
	case seen[notEncrypted] && len(seen) > 1:
		r.Encryption = mixedEncryption
	case seen[notEncrypted]:
		r.Encryption = notEncrypted
	case seen[encryptionNotKnown]:
		r.Encryption = encryptionNotKnown
	default:
		r.Encryption = encrypted
	}
	sort.SliceStable(r.Places, func(i, j int) bool {
		return encryptionOrder(r.Places[i].Encryption) < encryptionOrder(r.Places[j].Encryption)
	})
	r.File, r.Line = r.Places[0].File, r.Places[0].Line
	// The row is as sure as the surest call that decides its encryption.
	decides := r.Places[0].Encryption
	for _, p := range r.Places {
		if p.Encryption != decides {
			continue
		}
		if p.securityInferred == nil {
			r.securityInferred = nil
			return
		}
		if r.securityInferred == nil || p.Confidence > r.Confidence {
			r.securityInferred = p.securityInferred
		}
	}
}

// openRoutes are the production routes whose handler has no function in the
// index, so that what it calls is not stored.
type openRoutes struct {
	// inline handlers are written in the registration; the others name
	// something that is no function of the repository, or none that was found,
	// such as pprof.Index. example is one of these as written.
	inline, others int
	example        string
}

// addRoutes gives the rows the routes that lead to their calls (row SV-12).
func addRoutes(ctx context.Context, rd *reader, rows []outsideRow) (open openRoutes, err error) {
	routes, err := rd.nodes(httpTransport.EndpointKind)
	if err != nil {
		return open, err
	}
	for _, n := range routes {
		if handler, _ := n.Attributes["handler"].(string); handler == "" && inScope(n, scopeProduction) {
			if written, _ := n.Attributes["handler_inline"].(bool); written {
				open.inline++
				continue
			}
			open.others++
			if text, _ := n.Attributes["handler_expression"].(string); open.example == "" && len(text) <= 60 {
				open.example = text
			}
		}
	}
	var ids []string
	for _, r := range rows {
		for _, p := range r.Places {
			if p.ID != "" && !slices.Contains(ids, p.ID) {
				ids = append(ids, p.ID)
			}
		}
	}
	found, err := access.RoutesTo(ctx, rd.s, rd.repo, ids)
	if err != nil {
		return open, err
	}
	for i := range rows {
		seen := map[string]bool{}
		rows[i].RoutesKnown = open.inline+open.others == 0
		for _, p := range rows[i].Places {
			rows[i].RoutesKnown = rows[i].RoutesKnown && p.ID != ""
			for _, c := range found[p.ID] {
				if !seen[c.ID] {
					seen[c.ID] = true
					rows[i].Routes = append(rows[i].Routes, outsideRoute{ID: c.ID, Method: c.Method, Path: c.Path})
				}
			}
		}
		sort.Slice(rows[i].Routes, func(a, b int) bool {
			x, y := rows[i].Routes[a], rows[i].Routes[b]
			return x.Path < y.Path || x.Path == y.Path && x.Method < y.Method
		})
	}
	return open, nil
}

func outsideSystems(rd *reader, in securityInput) (securityKind, error) {
	out := securityKind{Kind: outsideKind, Groups: newGroups(), Notes: []securityNote{}, Read: securityRead{Files: len(in.files), NotRead: []string{}}}
	languages, err := rd.languages()
	if err != nil {
		return out, err
	}
	out.About = outsideAbout(languages)
	facts, err := readOutside(rd.ctx, rd, in)
	if err != nil {
		return out, err
	}
	if facts.open, err = addRoutes(rd.ctx, rd, facts.rows); err != nil {
		return out, err
	}
	rows, calls, files := []outsideRow{}, []outsideCall{}, map[string]bool{}
	link := func(file string, line int) *query.IDELink {
		return in.present.link(file, contract.Span{StartLine: line, EndLine: line})
	}
	var open []outsideRow
	for _, r := range facts.rows {
		out.Groups[r.Group]++
		if counted(r.Group) {
			out.Count++
			for _, p := range r.Places {
				files[p.File] = true
			}
			if r.NotEncrypted > 0 {
				open = append(open, r)
			}
		}
		if r.Group != secretplaces.GroupTest || in.withTests {
			for i := range r.Places {
				p := &r.Places[i]
				if p.IDE = link(p.File, p.Line); p.ID == "" && p.Node == "" {
					p.Source = in.present.sourceID(p.File)
				}
			}
			r.IDE = link(r.File, r.Line)
			rows = append(rows, r)
		}
	}
	for _, c := range facts.calls {
		if counted(c.Group) {
			out.NotKnown++
		}
		if c.Group != secretplaces.GroupTest || in.withTests {
			if c.IDE = link(c.File, c.Line); c.ID == "" && c.Node == "" {
				c.Source = in.present.sourceID(c.File)
			}
			calls = append(calls, c)
		}
	}
	for _, a := range outsideAssumptions {
		for _, r := range rows {
			if r.securityInferred != nil && r.Assumption == a.ID {
				a.Count++
				a.Confidence = max(a.Confidence, r.Confidence)
			}
		}
		if a.Count > 0 {
			out.Assumptions = append(out.Assumptions, a)
		}
	}
	out.InFiles, out.Rows, out.CallsNotKnown = len(files), rows, calls
	out.Read.LeftOut = outsideLeftOut(facts)
	found, err := readNotRead(rd, indexOf(in.runs), in.tests, scopeProduction)
	if err != nil {
		return out, err
	}
	for _, l := range found.Lines {
		if l.ID == notread.AreaOutside {
			sdks := securityLeftOut{Cause: leftSDKs, Count: len(l.Names), Text: l.sentence(), Files: []string{}}
			for _, f := range found.Frameworks {
				if f.Area == l.ID {
					sdks.Files = append(sdks.Files, f.all...)
				}
			}
			slices.Sort(sdks.Files)
			sdks.Files = slices.Compact(sdks.Files)
			out.Read.LeftOut = append(out.Read.LeftOut, sdks)
		}
	}
	out.Text = outsideText(out, len(open), facts)
	out.entries = firstOutside(open)
	return out, nil
}

// outsideText is the line under the count: what is not encrypted first, and
// never "none" without what is not known beside it.
func outsideText(k securityKind, open int, facts outsideFacts) string {
	out := "none seen unencrypted"
	switch {
	case open > 0:
		out = countOf(open, "is called", "are called") + " without encryption"
	case k.Count == 0:
		out = "none seen outside tests, examples and documentation in " + countOf(k.Read.Files, "file", "files")
	}
	if k.NotKnown > 0 {
		out += fmt.Sprintf(" · %d not known", k.NotKnown)
	}
	if n := len(setOf(append(slices.Clone(facts.notRead), facts.handed...)...)); n > 0 {
		out += " · requests in " + countOf(n, "file", "files") + " not read"
	}
	if open == 0 {
		for _, left := range k.Read.LeftOut {
			if left.Cause == leftSDKs {
				out += " · " + countOf(left.Count, "SDK", "SDKs") + " not read"
			}
		}
	}
	return out
}

// Causes of securityLeftOut for outside systems.
const (
	leftClients   = "clients_not_read"
	leftBaseClass = "base_class"
	leftInline    = "inline_handlers"
	leftHandlers  = "handlers_not_found"
	// leftSDKs are the libraries of outside systems, named (row FN-S11).
	leftSDKs = "sdks"
	// leftRoutes is why no route is listed (row FN-S13).
	leftRoutes = "routes_not_read"
)

func routesLeftOut(n *notReadHere) securityLeftOut {
	return securityLeftOut{Cause: leftRoutes, Count: len(n.Names), Text: n.Text, Files: []string{}}
}

func outsideLeftOut(f outsideFacts) []securityLeftOut {
	out := []securityLeftOut{}
	if n := len(f.handed); n > 0 {
		text := "1 class hands an address to its base class, and Graphvein did not see the request that uses it."
		if n > 1 {
			text = fmt.Sprintf("%d classes hand an address to their base class, and Graphvein did not see the requests that use it.", n)
		}
		out = append(out, securityLeftOut{Cause: leftBaseClass, Count: n, Text: text, Files: slices.Compact(slices.Clone(f.handed))})
	}
	files := slices.Clone(f.notRead)
	slices.Sort(files)
	if files = slices.Compact(files); len(files) > 0 {
		out = append(out, securityLeftOut{Cause: leftClients, Count: len(files), Text: countOf(len(files), "file sends", "files send") + " requests in a way whose addresses Graphvein does not read: " + strings.Join(f.labels, ", ") + ".", Files: files})
	}
	if n := f.open.inline; n > 0 && len(f.rows) > 0 {
		text := "1 route has its handler written in place, so which outside systems it calls is not known."
		if n > 1 {
			text = fmt.Sprintf("%d routes have their handler written in place, so which outside systems they call is not known.", n)
		}
		out = append(out, securityLeftOut{Cause: leftInline, Count: n, Text: text, Files: []string{}})
	}
	if n := f.open.others; n > 0 && len(f.rows) > 0 {
		named, such := "", ""
		if f.open.example != "" {
			named, such = " ("+f.open.example+")", ", such as "+f.open.example+","
		}
		text := "The handler of 1 route" + named + " is not in this repository or was not found, so which outside systems it calls is not known."
		if n > 1 {
			text = fmt.Sprintf("The handlers of %d routes%s are not in this repository or were not found, so which outside systems they call is not known.", n, such)
		}
		out = append(out, securityLeftOut{Cause: leftHandlers, Count: n, Text: text, Files: []string{}})
	}
	return out
}

// firstOutside is step 6 of the first list: the outside systems that are called
// without encryption, as one entry.
func firstOutside(rows []outsideRow) []securityEntry {
	if len(rows) == 0 {
		return nil
	}
	e := securityEntry{ID: outsideKind + ".not_encrypted", Step: stepNotEncrypted, Kind: outsideKind,
		Title: "The code calls " + countOf(len(rows), "outside system", "outside systems") + " without encryption"}
	var places []string
	fact := false
	for _, r := range rows {
		e.Keys = append(e.Keys, r.Key)
		places = append(places, fmt.Sprintf("`%s` in %s:%d", r.Host, shortPath(r.File), r.Line))
		fact = fact || r.securityInferred == nil
		if r.securityInferred != nil && (e.securityInferred == nil || r.Confidence > e.Confidence) {
			e.securityInferred = r.securityInferred
		}
	}
	if fact {
		e.securityInferred = nil
	} else {
		e.Title = "The code may call " + countOf(len(rows), "outside system", "outside systems") + " without encryption"
	}
	e.Detail = firstOf(places)
	return []securityEntry{e}
}

// routeOutside is one call to an outside system that a route leads to.
type routeOutside struct {
	Host string `json:"host"`
	outsidePlace
}

// outsideDepth bounds the calls followed from a handler, as RoutesTo does from
// the other end.
const outsideDepth = 8

// outsideOfRoute are the calls to outside systems that a route's handler leads
// to, those without encryption first; nil for a handler without a function.
func outsideOfRoute(ctx context.Context, rd *reader, in securityInput, endpoint contract.Node) ([]routeOutside, error) {
	handler, _ := endpoint.Attributes["handler"].(string)
	if handler == "" {
		return nil, nil
	}
	known, frontier := map[string]bool{handler: true}, []string{handler}
	held := map[string]bool{}
	for depth := 0; depth <= outsideDepth && len(frontier) > 0; depth++ {
		edges, err := rd.edgeKinds(frontier, []string{"calls", "contains"}, store.Outgoing)
		if err != nil {
			return nil, err
		}
		frontier = nil
		for _, e := range edges {
			if !traverse.FromCreated(e.Source, e) {
				continue
			}
			if e.Kind == "contains" && !traverse.Constructs(e) {
				held[e.Target] = true
			} else if !known[e.Target] {
				known[e.Target] = true
				frontier = append(frontier, e.Target)
			}
		}
	}
	facts, err := readOutside(ctx, rd, in)
	if err != nil {
		return nil, err
	}
	var out []routeOutside
	for _, r := range facts.rows {
		for _, p := range r.Places {
			if held[p.ID] {
				p.IDE = in.present.link(p.File, contract.Span{StartLine: p.Line, EndLine: p.Line})
				out = append(out, routeOutside{r.Host, p})
			}
		}
	}
	return out, nil
}
