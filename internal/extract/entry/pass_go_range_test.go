package entry

import (
	"slices"
	"testing"
)

// TestGoSwitchRunsOracle checks goSwitchRuns against the Go runtime
// itself (T126 class 3b): each shape is written once as a real switch on
// pointers, run for every tag, and once as the clause table the pass
// reads; the clauses each runs must agree.
func TestGoSwitchRunsOracle(t *testing.T) {
	a, b, c, d := new(int), new(int), new(int), new(int)
	objs := map[string]*int{"a": a, "b": b, "c": c, "d": d}
	type clause struct {
		values []string
		def    bool
		falls  bool
	}
	shapes := []struct {
		name    string
		clauses []clause
		run     func(x *int) []int
	}{
		{"plain", []clause{{values: []string{"a"}}, {values: []string{"b", "c"}}}, func(x *int) (out []int) {
			switch x {
			case a:
				out = append(out, 0)
			case b, c:
				out = append(out, 1)
			}
			return out
		}},
		{"default first", []clause{{def: true}, {values: []string{"a"}}}, func(x *int) (out []int) {
			switch x {
			default:
				out = append(out, 0)
			case a:
				out = append(out, 1)
			}
			return out
		}},
		{"duplicate value", []clause{{values: []string{"a"}}, {values: []string{"a", "b"}}}, func(x *int) (out []int) {
			y := a // a duplicate pointer case is legal when not a constant
			switch x {
			case a:
				out = append(out, 0)
			case y, b:
				out = append(out, 1)
			}
			return out
		}},
		{"fallthrough chain", []clause{{values: []string{"a"}, falls: true}, {values: []string{"b"}, falls: true}, {def: true}, {values: []string{"c"}}},
			func(x *int) (out []int) {
				switch x {
				case a:
					out = append(out, 0)
					fallthrough
				case b:
					out = append(out, 1)
					fallthrough
				default:
					out = append(out, 2)
				case c:
					out = append(out, 3)
				}
				return out
			}},
		{"fallthrough into default", []clause{{values: []string{"a"}, falls: true}, {def: true, falls: true}, {values: []string{"b"}}},
			func(x *int) (out []int) {
				switch x {
				case a:
					out = append(out, 0)
					fallthrough
				default:
					out = append(out, 1)
					fallthrough
				case b:
					out = append(out, 2)
				}
				return out
			}},
		{"no match no default", []clause{{values: []string{"a"}}}, func(x *int) (out []int) {
			switch x {
			case a:
				out = append(out, 0)
			}
			return out
		}},
	}
	for _, s := range shapes {
		for name, x := range objs {
			table := make([]goClause, len(s.clauses))
			for i, cl := range s.clauses {
				table[i] = goClause{def: cl.def, falls: cl.falls}
				for _, v := range cl.values {
					table[i].matches = table[i].matches || objs[v] == x
				}
			}
			got, want := goSwitchRuns(table), s.run(x)
			if !slices.Equal(got, want) {
				t.Errorf("%s, tag %s: the pass runs clauses %v, Go runs %v", s.name, name, got, want)
			}
		}
	}
}
