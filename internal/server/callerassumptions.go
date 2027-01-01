package server

import (
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/clients"
	"github.com/graphvein/graphvein/internal/query"
	"github.com/graphvein/graphvein/internal/uncalled"
)

// callerAssumption is one assumption the links of a route's callers rest
// on, stated once per answer: the callers name its id. Rule is the claim
// row (or "origin"), Text the whole sentence, Short the one for a list
// that shows Places beside it.
type callerAssumption struct {
	ID     string   `json:"id"`
	Rule   string   `json:"rule"`
	Text   string   `json:"text"`
	Short  string   `json:"short,omitempty"`
	Places []string `json:"places,omitempty"`
}

// callerAssumptions gathers the assumptions of a route's callers.
type callerAssumptions struct {
	list []callerAssumption
	ids  map[[2]string]string
	n    map[string]int
}

// of returns the ids of the assumptions the link of call to route rests
// on, and adds the ones not stated yet.
func (c *callerAssumptions) of(call contract.Node, route string) []string {
	return c.add(clients.PlacedLinkAssumptions(call.Attributes, route))
}

// add returns the ids of the assumptions of list and adds the ones not
// stated yet.
func (c *callerAssumptions) add(list []clients.LinkAssumption) []string {
	var out []string
	for _, a := range list {
		key := [2]string{a.ID, a.Text}
		id := c.ids[key]
		if id == "" {
			if c.ids == nil {
				c.ids, c.n = map[[2]string]string{}, map[string]int{}
			}
			c.n[a.ID]++
			id = a.ID
			if c.n[a.ID] > 1 {
				id += "." + strconv.Itoa(c.n[a.ID])
			}
			c.ids[key] = id
			c.list = append(c.list, callerAssumption{ID: id, Rule: a.ID, Text: a.Text, Short: a.Short, Places: a.Places})
		}
		out = append(out, id)
	}
	return out
}

// placeLinks adds the editor link of every place the assumptions rest on
// to links (shape_links).
func (c *callerAssumptions) placeLinks(p *presenter, links map[string]*query.IDELink) map[string]*query.IDELink {
	for _, a := range c.list {
		links = placeLinks(p, links, a.Places)
	}
	return links
}

// placeLinks adds the editor link of every place ("file:line") to links,
// built as those of a route's shape chips. A place without a line, or
// without a link, has none; links stays nil while nothing is linked, so an
// omitempty field stays absent.
func placeLinks(p *presenter, links map[string]*query.IDELink, places []string) map[string]*query.IDELink {
	for _, at := range places {
		i := strings.LastIndexByte(at, ':')
		if i <= 0 || links[at] != nil {
			continue
		}
		line, err := strconv.Atoi(at[i+1:])
		if err != nil || line < 1 {
			continue
		}
		link := p.link(at[:i], contract.Span{StartLine: line, EndLine: line})
		if link == nil {
			continue
		}
		if links == nil {
			links = map[string]*query.IDELink{}
		}
		links[at] = link
	}
	return links
}

// listedPlaces are the places the lists of an endpoint's page name: the entry
// points that share code with it, and the calls that could not be followed. A
// call of another repository is left out, since the links are of this one.
func listedPlaces(shares *sharesCode, u *uncalled.Result) []string {
	var out []string
	if shares != nil {
		for _, e := range shares.Entries {
			if e.Line != nil {
				out = append(out, shapeLinkKey(e.File, *e.Line))
			}
		}
	}
	if u != nil {
		for _, list := range [][]uncalled.Call{u.Possible, u.UnknownAddress} {
			for _, c := range list {
				if c.Repository == "" {
					out = append(out, shapeLinkKey(c.File, c.Line))
				}
			}
		}
	}
	return out
}

// linksOf are the editor links of places by "file:line", with their state;
// nil and nil when none has a link.
func (h *apiHandler) linksOf(rd *reader, editor *editorChoice, places []string) (*ideStatus, map[string]*query.IDELink, error) {
	if len(places) == 0 {
		return nil, nil, nil
	}
	hashes, err := rd.fileHashes()
	if err != nil {
		return nil, nil, err
	}
	p := h.newPresenter(hashes, editor)
	links := placeLinks(p, nil, places)
	if links == nil {
		return nil, nil, nil
	}
	return &p.ide, links, nil
}

// assumptionPlaces are the editor links of the places the assumptions of an
// answer's links rest on. PlaceLinks maps each "file:line" to its link, as
// shape_links of GET /api/v0/api/endpoint does; IDE is the state of these
// links. An answer has both, or neither when no place has a link.
type assumptionPlaces struct {
	IDE        ideStatus                 `json:"ide"`
	PlaceLinks map[string]*query.IDELink `json:"place_links"`
}

// assumptionPlaces builds the editor links of lists for an answer whose
// other parts need no presenter; nil when no assumption names a place.
func (h *apiHandler) assumptionPlaces(rd *reader, editor *editorChoice, lists [][]clients.LinkAssumption) (*assumptionPlaces, error) {
	placed := false
	for _, list := range lists {
		for _, a := range list {
			placed = placed || len(a.Places) > 0
		}
	}
	if !placed {
		return nil, nil
	}
	hashes, err := rd.fileHashes()
	if err != nil {
		return nil, err
	}
	return linkAssumptionPlaces(h.newPresenter(hashes, editor), lists), nil
}

func linkAssumptionPlaces(p *presenter, lists [][]clients.LinkAssumption) *assumptionPlaces {
	var links map[string]*query.IDELink
	for _, list := range lists {
		links = assumptionLinks(p, links, list)
	}
	if links == nil {
		return nil
	}
	return &assumptionPlaces{IDE: p.ide, PlaceLinks: links}
}

// assumptionLinks is placeLinks for the places of a link's assumptions.
func assumptionLinks(p *presenter, links map[string]*query.IDELink, list []clients.LinkAssumption) map[string]*query.IDELink {
	for _, a := range list {
		links = placeLinks(p, links, a.Places)
	}
	return links
}
