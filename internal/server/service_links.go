package server

import (
	"fmt"
	"math"
	"net/http"
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/identity"
	"github.com/graphvein/graphvein/internal/extract/outbound"
	"github.com/graphvein/graphvein/internal/extract/outboundlink"
	"github.com/graphvein/graphvein/internal/index"
	"github.com/graphvein/graphvein/internal/routeservice"
)

// This file holds the addresses of a named service (ADR 0121, rows RS-18
// to RS-20): the addresses offered for a folder, the check of a typed one
// and the links an answer adds and removes. A stored call names the address
// it goes to (service_identity.address), and the linker the index run uses
// matches it, so a preview and the next index run say the same.

const serviceAddressPath = "/api/v0/services/name/address"

// callAt is one call: what it requests and where it is.
type callAt struct {
	Name string `json:"name"`
	File string `json:"file"`
	Line int    `json:"line"`
}

// addressPreset is an address offered for a service, with the calls that go
// to it. File and Line are the deployment file that states it, for a picked
// Compose or Kubernetes service.
type addressPreset struct {
	Address string   `json:"address"`
	Calls   []callAt `json:"calls"`
	File    *string  `json:"file"`
	Line    *int     `json:"line"`
}

// answeredBase is a base that has an answer in "Help Graphvein read more",
// which wins over an address (row RS-20).
type answeredBase struct {
	Base    string `json:"base"`
	Address string `json:"address"`
	Calls   int    `json:"calls"`
}

// leftOutCalls are the calls to an address that does not reach the service
// from where they run; Reason is "container" or "own_port".
type leftOutCalls struct {
	Address string   `json:"address"`
	Reason  string   `json:"reason"`
	Calls   []callAt `json:"calls"`
}

// linkEffect is what an answer does to links (row RS-20).
type linkEffect struct {
	Service string   `json:"service"`
	Added   []callAt `json:"added"`
	Removed []callAt `json:"removed"`
	// Unlinked go to an address of the service, where no route matches
	// them (a call to the bare address included: link precision row LF-1).
	Unlinked []callAt       `json:"unlinked"`
	Answered []answeredBase `json:"answered"`
	// LeftOut go to an address on localhost from code for which localhost
	// is not the service's machine.
	LeftOut   []leftOutCalls `json:"left_out"`
	Addresses []string       `json:"addresses"`
	// Confidence is the lowest of the added links.
	Confidence float64 `json:"confidence"`
}

func (l linkEffect) empty() bool {
	return len(l.Added)+len(l.Removed)+len(l.Unlinked)+len(l.Answered)+len(l.LeftOut) == 0
}

type addressRequest struct {
	Folder string `json:"folder"`
	// Service is the name picked so far, "" for none.
	Service string `json:"service"`
	Address string `json:"address"`
}

// addressCheck is the answer for a typed address. No part of the typed text
// but the host and the port is in it, or in any message.
type addressCheck struct {
	APIVersion int      `json:"api_version"`
	Address    string   `json:"address"`
	Refused    *string  `json:"refused"`
	Note       *string  `json:"note"`
	Calls      []callAt `json:"calls"`
}

// addressed is one stored request that names the address it goes to.
type addressed struct {
	call    contract.Node
	address string
	// from is the gateway that sends the request there, "" for the call.
	from string
	// env is the variable that gives the address, alone whether the
	// call spells the address itself, in its only alternative.
	env   string
	alone bool
	// path is what the address receives.
	path     string
	trailing bool
	// template is the path the call itself writes.
	template string
	// join is how the client joins that path to its base (row OB-A11).
	join string
	// base is the request's base key; expression its whole base
	// expression, for a clients.env_bases answer.
	base, expression string
	// listed marks a request a listed address linked at the last index
	// run, or placed without a route; target its route.
	listed bool
	target string
	open   bool // unplaced
}

func (a addressed) at(name string) callAt {
	c := callAt{Name: name, File: a.call.File}
	if a.call.Span != nil {
		c.Line = a.call.Span.StartLine
	}
	return c
}

func (a addressed) requester() identity.Requester {
	return identity.Requester{File: a.call.File, From: a.from, Env: a.env}
}

func (a addressed) method() string {
	m, _ := a.call.Attributes["method"].(string)
	return m
}

// addressedCalls are the production requests that name an address: those no
// service is known for, those a listed address placed, and those to a
// public host.
// linked are the other links of these calls, by call and route.
func addressedCalls(calls []contract.Node, model *identity.Model) (out []addressed, linked map[[2]string]bool) {
	linked = map[[2]string]bool{}
	for _, c := range calls {
		if !production(c) {
			continue
		}
		for _, v := range anyList(c.Attributes["paths"]) {
			e, ok := v.(map[string]any)
			if !ok {
				continue
			}
			attrs := c.Attributes
			if e["conditional"] == true {
				attrs = e
			}
			si, _ := e["service_identity"].(map[string]any)
			if si == nil {
				si, _ = c.Attributes["service_identity"].(map[string]any)
			}
			text := func(m map[string]any, key string) string { s, _ := m[key].(string); return s }
			a := addressed{call: c, address: text(si, "address"), from: text(si, "address_from"), trailing: e["trailing_slash"] == true, template: text(e, "template"), join: text(e, "base_join"), base: outbound.BaseKey(attrs, e)}
			switch text(e, "form") {
			case outbound.URLTemplateEnvBase, outbound.URLTemplateOtherBase, "":
				a.expression = text(attrs, "base_expression")
			}
			for _, m := range []map[string]any{attrs, e} {
				for _, key := range []string{"base_env", "authority_host_env"} {
					if v := text(m, key); v != "" {
						a.env = v
					}
				}
			}
			a.alone = a.from == "" && a.env == "" && attrs["may_call_one_of"] == nil && c.Attributes["may_call_one_of"] == nil
			status := text(e, "status")
			switch {
			case slices.Contains(stringList(si["assumes"]), outbound.AssumeDeclaredAddress):
				a.listed = true
				if cands := stringList(e["candidates"]); status == "linked" && len(cands) > 0 {
					a.target = cands[0]
				}
			case status == outbound.CallStatusUnplaced && a.address != "":
				a.open = true
			case attrs["declared_base"] != nil || e["declared_base"] != nil || attrs["declared_env_base"] != nil || e["declared_env_base"] != nil:
				// An answer in "Help Graphvein read more" decided it.
			case status == outbound.CallStatusExternal:
				a.address = model.ExternalAddress(c.File, attrs, e)
			default:
				a.address = ""
			}
			if cands := stringList(e["candidates"]); !a.listed && status == "linked" && len(cands) > 0 {
				linked[[2]string{c.Identity, cands[0]}] = true
			}
			if a.address == "" {
				continue
			}
			for _, p := range []string{text(si, "gateway_path"), text(si, "address_path"), text(e, "endpoint_path"), text(e, "template")} {
				if p != "" {
					a.path = p
					break
				}
			}
			if a.path != "/" && strings.HasSuffix(a.path, "/") {
				a.path, a.trailing = strings.TrimSuffix(a.path, "/"), true
			}
			out = append(out, a)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		x, y := out[i].at(""), out[j].at("")
		if x.File != y.File {
			return x.File < y.File
		}
		return x.Line < y.Line
	})
	return out, linked
}

// linking is the addresses of one state of graphvein.yaml: what each
// request that names one becomes at the next index run.
type linking struct {
	model    *identity.Model
	declared outbound.Declarations
	links    *outboundlink.Linker
}

func (d nameData) linking(cfg config.Config) linking {
	declared := index.OutboundDeclarations(cfg, d.identity, d.files)
	return linking{identity.NewModel(d.identity).Declare(declared), declared, d.linker}
}

// outcome is what becomes of a request: the service it goes to by its
// address, and the route with the link's confidence.
type outcome struct {
	service    *outbound.NamedService
	target     string
	confidence float64
	answered   bool
	// left says why the service listed for the address does not get it.
	left string
}

func (l linking) of(a addressed) outcome {
	if l.declared.Answers(a.base, a.expression) {
		// A value whose host and port are this address says where the call
		// goes, not to which service: the address still decides (row SI-D4
		// places the value by the rows below it).
		v, _ := l.declared.Value(a.expression)
		scheme, host, port, basePath, _ := v.Origin()
		if l.declared.Declared(a.base) != "" || config.URLAddress(host, port, scheme) != a.address {
			return outcome{answered: true}
		}
		a.path = outbound.JoinPath(basePath, a.template, a.join)
	}
	s, left := l.model.AddressService(a.address, a.requester())
	if s == nil {
		return outcome{left: left}
	}
	out := outcome{service: s}
	confidence, ok := outboundlink.Confidence(outbound.RowDeclaredAddress, []string{outbound.AssumeDeclaredAddress})
	if !ok {
		return out
	}
	// The host too: the matcher reads a call with an origin by its own rules.
	host, port := config.SplitServiceAddress(a.address)
	id := outbound.Identity{Row: outbound.RowDeclaredAddress, Placed: true, Endpoint: s.Folders[0], More: s.Folders[1:], Exclude: s.Exclude, Host: host, Port: port, Confidence: confidence}
	if r := l.links.Link(id, a.method(), a.path, a.trailing, false); r.Status == "linked" {
		out.target, out.confidence = r.Candidates[0], r.Confidence
		if other, ok := outboundlink.Confidence(outbound.RowDeclaredAddress, []string{outbound.AssumeDeclaredAddress, "SI-V3"}); ok && !a.alone {
			out.confidence = min(out.confidence, other)
		}
	}
	return out
}

// routeName is a stored route as the views write it: method and path.
func (d nameData) routeName(id string) string {
	n, ok := d.routeNodes[id]
	if !ok {
		return id
	}
	method := ""
	if m := stringAttr(n, "method"); m != nil {
		method = *m + " "
	}
	return method + routeLabel(n, nil)
}

// once is one call and what it sends where: two alternatives that send the
// same are one.
func (a addressed) once() string {
	return a.call.Identity + "\x00" + a.address + "\x00" + a.sent()
}

func (a addressed) sent() string {
	path := a.path
	if a.trailing {
		path += "/"
	}
	return strings.TrimSpace(a.method() + " " + path)
}

// linkEffect compares the stored index with the next index run after the
// edit to after, for the requests the folder's entry decides.
func (d nameData) linkEffect(folder, service string, after config.Config) linkEffect {
	out := linkEffect{Service: service, Added: []callAt{}, Removed: []callAt{}, Unlinked: []callAt{}, Answered: []answeredBase{}, LeftOut: []leftOutCalls{}, Addresses: []string{}, Confidence: math.Inf(1)}
	entry := func(c config.Config) []string {
		for _, s := range c.ServiceFolders {
			if s.Folder == folder {
				return s.Addresses
			}
		}
		return nil
	}
	old, next := entry(d.cfg), entry(after)
	out.Addresses = append(out.Addresses, next...)
	was, will := d.here(), d.linking(after)
	answered := map[answeredBase]int{}
	left := map[[2]string][]callAt{}
	// A call has one link to a route, however many of its alternatives
	// reach it: each pair counts once.
	type pair struct{ call, route string }
	have, then, said := map[pair]bool{}, map[pair]bool{}, map[pair]bool{}
	for _, a := range d.addressed {
		have[pair{a.call.Identity, a.target}] = true
		then[pair{a.call.Identity, will.of(a).target}] = true
	}
	for p := range d.linked {
		have[pair{p[0], p[1]}], then[pair{p[0], p[1]}] = true, true
	}
	once := func(a addressed, what string) bool {
		p := pair{a.call.Identity, what}
		again := said[p]
		said[p] = true
		return !again
	}
	for _, a := range d.addressed {
		x, y := was.of(a), will.of(a)
		mine := slices.Contains(next, a.address)
		if !mine && !slices.Contains(old, a.address) && x.target == y.target {
			continue
		}
		switch {
		case y.answered:
			if mine {
				answered[answeredBase{Base: a.base, Address: a.address}]++
			}
		case y.target != "" && y.target != a.target:
			if !have[pair{a.call.Identity, y.target}] && once(a, y.target) {
				out.Added = append(out.Added, a.at(d.routeName(y.target)))
				out.Confidence = min(out.Confidence, y.confidence)
			}
		case y.target == "" && a.target != "":
			if !then[pair{a.call.Identity, a.target}] && once(a, a.target) {
				out.Removed = append(out.Removed, a.at(d.routeName(a.target)))
			}
		case mine && y.service != nil && y.target == "":
			if once(a, "?"+a.sent()) {
				out.Unlinked = append(out.Unlinked, a.at(a.sent()))
			}
		}
		if mine && y.left != "" && once(a, "left "+a.sent()) {
			k := [2]string{a.address, y.left}
			left[k] = append(left[k], a.at(a.sent()))
		}
	}
	for k, n := range answered {
		k.Calls = n
		out.Answered = append(out.Answered, k)
	}
	sort.Slice(out.Answered, func(i, j int) bool {
		a, b := out.Answered[i], out.Answered[j]
		if a.Base != b.Base {
			return a.Base < b.Base
		}
		return a.Address < b.Address
	})
	for k, calls := range left {
		out.LeftOut = append(out.LeftOut, leftOutCalls{Address: k[0], Reason: k[1], Calls: calls})
	}
	sort.Slice(out.LeftOut, func(i, j int) bool {
		return out.LeftOut[i].Address+out.LeftOut[i].Reason < out.LeftOut[j].Address+out.LeftOut[j].Reason
	})
	if len(out.Added) == 0 {
		out.Confidence = 0
	}
	return out
}

// asService is the service an answer would make of folder.
func (d nameData) asService(folder, service string) outbound.NamedService {
	if service == "" || config.ServiceFolderProblem(folder, service) != "" {
		service = "x"
	}
	list := []config.ServiceFolder{{Folder: folder, Service: service}}
	for _, s := range d.declared {
		if s.Folder != folder {
			list = append(list, config.ServiceFolder{Folder: s.Folder, Service: s.Service})
		}
	}
	for _, s := range routeservice.Named(d.identity, list) {
		if slices.Contains(s.Folders, folder) {
			return s
		}
	}
	return outbound.NamedService{Name: config.ServiceRefName(service), Reference: service, Folders: []string{folder}}
}

// addressRefused says why address can't be listed for folder's service, or
// "" when it can.
func (d nameData) addressRefused(model *identity.Model, address, folder string, s outbound.NamedService) string {
	if by, taken := config.AddressOwner(d.declared, address, folder); taken {
		return fmt.Sprintf("%s already belongs to %s (%s:%d).", address, by.Name(), config.File, by.Line)
	}
	p := model.AddressProblem(address, s)
	if p == nil {
		return ""
	}
	if p.File == config.File {
		for _, e := range d.declared {
			if e.Name() == p.Owner {
				p.Line = e.Line
			}
		}
	}
	return p.Text()
}

// addressPresets are row RS-19: the addresses of requests no known service
// answers, and those listed for the folder already.
func (d nameData) addressPresets(folder string, listed []string) []addressPreset {
	model := d.model()
	s := d.asService(folder, "")
	own := outbound.Identity{Placed: true, Endpoint: folder, Exclude: s.Exclude, Host: "service", Confidence: 1}
	here := d.here()
	matching := map[string]int{}
	calls := map[string][]callAt{}
	said := map[string]bool{}
	var order []string
	for _, a := range d.addressed {
		mine := slices.Contains(listed, a.address)
		if !a.open && !(mine && a.listed) || here.of(a).answered || model.LeftOut(s, a.address, a.requester()) {
			continue
		}
		if said[a.once()] {
			continue
		}
		said[a.once()] = true
		if calls[a.address] == nil {
			if !mine && d.addressRefused(model, a.address, folder, s) != "" {
				continue
			}
			order = append(order, a.address)
		}
		calls[a.address] = append(calls[a.address], a.at(a.sent()))
		if d.linker.Link(own, a.method(), a.path, a.trailing, false).Status == "linked" {
			matching[a.address]++
		}
	}
	sort.SliceStable(order, func(i, j int) bool {
		a, b := order[i], order[j]
		if matching[a] != matching[b] {
			return matching[a] > matching[b]
		}
		if len(calls[a]) != len(calls[b]) {
			return len(calls[a]) > len(calls[b])
		}
		return a < b
	})
	for _, a := range listed {
		if calls[a] == nil {
			order = append(order, a)
		}
	}
	out := make([]addressPreset, 0, len(order))
	for _, a := range order {
		out = append(out, addressPreset{Address: a, Calls: append([]callAt{}, calls[a]...)})
	}
	return out
}

// statedAddresses are the addresses the deployment files state for a
// picked service: its name with each port its file declares, and a
// Kubernetes Service's longer names that calls use.
func (d nameData) statedAddresses(folder, reference string, file *string, line *int) []addressPreset {
	model := d.model()
	hosts, ports := model.ServiceAddresses(reference)
	s := d.asService(folder, reference)
	out := []addressPreset{}
	for i, h := range hosts {
		for _, p := range ports {
			address := h + ":" + p
			calls := d.callsTo(address, s)
			if i > 0 && len(calls) == 0 || d.addressRefused(model, address, folder, s) != "" {
				continue
			}
			out = append(out, addressPreset{Address: address, Calls: calls, File: file, Line: line})
		}
	}
	return out
}

// callsTo are the requests an address of s would place.
func (d nameData) callsTo(address string, s outbound.NamedService) []callAt {
	here, model := d.here(), d.model()
	out, said := []callAt{}, map[string]bool{}
	for _, a := range d.addressed {
		if a.address == address && !here.of(a).answered && !said[a.once()] && !model.LeftOut(s, address, a.requester()) {
			said[a.once()] = true
			out = append(out, a.at(a.sent()))
		}
	}
	return out
}

// answered are the requests to one of the offered or listed addresses that
// an answer in "Help Graphvein read more" decides.
func (d nameData) answered() []answeredBase {
	here := d.here()
	at := map[answeredBase]int{}
	for _, a := range d.addressed {
		if here.of(a).answered {
			at[answeredBase{Base: a.base, Address: a.address}]++
		}
	}
	out := []answeredBase{}
	for k, n := range at {
		k.Calls = n
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Address+out[i].Base < out[j].Address+out[j].Base })
	return out
}

// nameCache holds what one answer asks for several times.
type nameCache struct {
	model *identity.Model
	here  *linking
}

// model is the identity facts with the services graphvein.yaml names.
func (d nameData) model() *identity.Model {
	if d.cache.model == nil {
		d.cache.model = identity.NewModel(d.identity).Declare(outbound.Declarations{Named: routeservice.Named(d.identity, d.declared), Tests: d.cfg.Tests})
	}
	return d.cache.model
}

// here is linking for graphvein.yaml as it is.
func (d nameData) here() linking {
	if d.cache.here == nil {
		l := d.linking(d.cfg)
		d.cache.here = &l
	}
	return *d.cache.here
}

// readAddress reduces a typed address to what is kept and says why it is
// refused, for the check and for the preview.
func (d nameData) readAddress(folder, service, typed string) addressCheck {
	read := config.ReadServiceAddress(typed)
	out := addressCheck{Address: read.Address, Calls: []callAt{}}
	if read.Problem != "" {
		out.Refused = &read.Problem
		return out
	}
	s := d.asService(folder, service)
	if r := d.addressRefused(d.model(), read.Address, folder, s); r != "" {
		out.Refused = &r
		return out
	}
	var notes []string
	if n := len(read.LeftOut); n > 0 {
		list, verb := read.LeftOut[0], "is"
		if n > 1 {
			list, verb = strings.Join(read.LeftOut[:n-1], ", ")+" and "+read.LeftOut[n-1], "are"
		}
		notes = append(notes, fmt.Sprintf("Only %s is kept. The %s %s left out.", read.Address, list, verb))
	}
	if read.Written != "" {
		notes = append(notes, fmt.Sprintf("%s covers %s too.", read.Address, read.Written))
	}
	name := s.Name
	if service == "" {
		name = "the code in " + folder + "/"
	}
	if note := d.model().AddressNote(read.Address, name); note != "" {
		notes = append(notes, note)
	}
	if len(notes) > 0 {
		out.Note = newPtr(strings.Join(notes, " "))
	}
	out.Calls = d.callsTo(read.Address, s)
	return out
}

// serviceAddressHandler answers the check of a typed address.
type serviceAddressHandler struct{ opt Options }

func (h serviceAddressHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, err := h.check(w, r)
	answer(w, r, h.opt, body, err)
}

func (h serviceAddressHandler) check(w http.ResponseWriter, r *http.Request) (any, error) {
	var req addressRequest
	if err := readNameBody(w, r, &req, "one JSON object with folder, service and address expected"); err != nil {
		return nil, err
	}
	if p := config.ServiceFolderProblem(req.Folder, "x"); p != "" {
		return nil, badRequest("%s", p)
	}
	d, err := serviceNameHandler(h).read(r.Context())
	if err != nil {
		return nil, err
	}
	return d.readAddress(req.Folder, req.Service, req.Address), nil
}
