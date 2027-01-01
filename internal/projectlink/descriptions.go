package projectlink

import (
	"slices"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/store"
)

// UnplacedDescription is an API description of a member whose server is not
// known: its operations without a link (row PL-R17).
type UnplacedDescription struct {
	Repository string `json:"repository"`
	File       string `json:"file"`
	// Operations counts the operations without a link, Matching those whose
	// method and path another member has a route for.
	Operations int    `json:"operations"`
	Matching   int    `json:"matching"`
	Reason     string `json:"reason"`
	// Providers are the members that have a route for every operation of the
	// description that matches any member, the linked ones included. Equal methods and paths do not show that one of them is the server.
	Providers []string `json:"providers"`
}

// UnplacedDescriptions lists the API descriptions of a stored pass whose server
// is not known, in the order of their outcomes.
func UnplacedDescriptions(set store.ProjectLinkSet) []UnplacedDescription {
	out := []UnplacedDescription{}
	at := map[document]int{}
	operations := map[store.ProjectNodeRef]bool{}
	for _, o := range set.Outcomes {
		if o.Row != RowSpecUnplaced || operations[o.Source] {
			continue
		}
		operations[o.Source] = true
		_, file, _, err := contract.ParseIdentity(o.Source.Identity)
		if err != nil {
			continue
		}
		key := document{o.Source.Repository, file}
		i, ok := at[key]
		if !ok {
			i = len(out)
			at[key] = i
			out = append(out, UnplacedDescription{Repository: key.repository, File: file, Reason: o.Reason, Providers: []string{}})
		}
		d := &out[i]
		d.Operations++
		if len(o.Candidates) == 0 {
			continue
		}
		var members []string
		if o.CandidateCount <= len(o.Candidates) {
			// Else members may be missing in the list: none is named.
			for _, c := range o.Candidates {
				if !slices.Contains(members, c.Repository) {
					members = append(members, c.Repository)
				}
			}
		}
		if d.Matching++; d.Matching == 1 {
			d.Providers = append(d.Providers, members...)
		} else {
			d.Providers = slices.DeleteFunc(d.Providers, func(m string) bool { return !slices.Contains(members, m) })
		}
	}
	// A linked operation of the same description is served by its target alone.
	for _, l := range set.Links {
		_, file, _, err := contract.ParseIdentity(l.Source.Identity)
		if i, ok := at[document{l.Source.Repository, file}]; ok && err == nil && l.Kind == KindDocumentsRoute {
			out[i].Providers = slices.DeleteFunc(out[i].Providers, func(m string) bool { return m != l.Target.Repository })
		}
	}
	return out
}
