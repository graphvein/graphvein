package entry

// graphQuery answers a recursive question about the nodes of a graph (does
// every use of this name stay in view, may this function run), reading each
// node once per question however the nodes refer to each other (T155).
//
// A node asked again while it is being read gets the assumed answer, as a
// cycle adds nothing of its own. An answer that rests on such an assumption
// is kept only until the outermost question is answered; every other answer
// is kept for good.
type graphQuery[K comparable, V any] struct {
	kept, trial map[K]V
	open        map[K]bool
	// cut says that the question under way used an assumed answer.
	cut bool
}

func newGraphQuery[K comparable, V any]() *graphQuery[K, V] {
	return &graphQuery[K, V]{kept: map[K]V{}, trial: map[K]V{}, open: map[K]bool{}}
}

// ask answers the question about k. final reports an answer no assumption
// can change (a found refusal, a found way to run): it is kept for good.
func (q *graphQuery[K, V]) ask(k K, assumed V, final func(V) bool, read func() V) V {
	if v, ok := q.kept[k]; ok {
		return v
	}
	if v, ok := q.trial[k]; ok {
		return v
	}
	if q.open[k] {
		q.cut = true
		return assumed
	}
	goStep()
	q.open[k] = true
	v := read()
	delete(q.open, k)
	switch {
	case len(q.open) == 0:
		q.kept[k] = v
		if !q.cut {
			for x, y := range q.trial {
				q.kept[x] = y
			}
		}
		clear(q.trial)
		q.cut = false
	case final(v):
		q.kept[k] = v
	default:
		q.trial[k] = v
	}
	return v
}
