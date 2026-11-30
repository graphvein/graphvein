package rust

import (
	"strconv"
	"strings"
)

// Version requirements as the Cargo reference ("Specifying Dependencies",
// "Version requirement syntax") gives them, for T109 Revision 6 (row
// CA-7: cargo ignores a lock entry whose version the manifest's
// requirement does not meet). Pre-release versions and requirements are
// not read.

type semver [3]int

func parseVersion(v string) (semver, bool) {
	var out semver
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

func (a semver) less(b semver) bool {
	for i := 0; i < 3; i++ {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return false
}

// reqMatches reports whether a version meets a requirement; ok is false
// for a requirement or version this reader does not read.
func reqMatches(req, version string) (match, ok bool) {
	v, ok := parseVersion(version)
	if !ok || strings.TrimSpace(req) == "" {
		return false, false
	}
	for _, c := range strings.Split(req, ",") {
		lo, hi, hasHi, ok := comparator(strings.TrimSpace(c))
		if !ok {
			return false, false
		}
		if v.less(lo) || hasHi && !v.less(hi) {
			return false, true
		}
	}
	return true, true
}

// comparator returns the range [lo, hi) one comparator allows.
func comparator(c string) (lo, hi semver, hasHi, ok bool) {
	op := ""
	for _, o := range []string{">=", "<=", ">", "<", "=", "^", "~"} {
		if strings.HasPrefix(c, o) {
			op, c = o, strings.TrimSpace(c[len(o):])
			break
		}
	}
	if c == "*" && op == "" {
		return semver{}, semver{}, false, true
	}
	parts := strings.Split(c, ".")
	if len(parts) == 0 || len(parts) > 3 {
		return lo, hi, false, false
	}
	var nums []int
	wild := false
	for _, p := range parts {
		if p == "*" || p == "x" || p == "X" {
			wild = true
			continue
		}
		if wild {
			return lo, hi, false, false
		}
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return lo, hi, false, false
		}
		nums = append(nums, n)
	}
	if len(nums) == 0 {
		return lo, hi, false, op == ""
	}
	if wild && op != "" {
		return lo, hi, false, false
	}
	var base semver
	copy(base[:], nums)
	// next is the first version past the partial version nums.
	next := func(n []int) semver {
		var s semver
		copy(s[:], n)
		s[len(n)-1]++
		for i := len(n); i < 3; i++ {
			s[i] = 0
		}
		return s
	}
	switch op {
	case "", "^":
		if wild {
			return base, next(nums), true, true
		}
		// The left-most non-zero component stays (a component left out
		// counts as the place that may change).
		for i, n := range nums {
			if n != 0 || i == len(nums)-1 {
				return base, next(nums[:i+1]), true, true
			}
		}
	case "~":
		if len(nums) == 1 {
			return base, next(nums), true, true
		}
		return base, next(nums[:2]), true, true
	case "=":
		if len(nums) == 3 {
			return base, next(nums), true, true
		}
		return base, next(nums), true, true
	case ">=":
		return base, hi, false, true
	case ">":
		return next(nums), hi, false, true
	case "<":
		return semver{}, base, true, true
	case "<=":
		return semver{}, next(nums), true, true
	}
	return lo, hi, false, false
}
