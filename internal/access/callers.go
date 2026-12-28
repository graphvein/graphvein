package access

import "context"

// RoutesTo are the production routes that lead to each call, through their
// handler or a step before it, over the stored `calls` edges. A call that is not
// in the answer has none that was seen, which is no proof that none leads to it.
func RoutesTo(ctx context.Context, s Reader, repository string, calls []string) (map[string][]Caller, error) {
	out := map[string][]Caller{}
	if len(calls) == 0 {
		return out, nil
	}
	found, err := newSettler(ctx, s, Across{}).reach(repository, calls)
	if err != nil {
		return nil, err
	}
	for id, r := range found {
		seen := map[string]bool{}
		for _, list := range [][]Caller{r.routes, r.early, r.asked} {
			for _, c := range list {
				if !seen[c.ID] {
					seen[c.ID] = true
					out[id] = append(out[id], c)
				}
			}
		}
	}
	return out, nil
}
