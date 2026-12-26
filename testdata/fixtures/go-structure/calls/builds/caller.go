// Package builds holds the call cases of rows GS-C1 to GS-C3 for
// declarations that not every build holds.
package builds

import "example.test/structure/calls/variants"

type base struct{}

func (base) Close() {}

// Plain has no other way to get a method.
type Plain struct{ n int }

// Holder gets Close from base where the build has no Close of its own.
type Holder struct{ base }

// Umask is a function on Windows and a variable elsewhere: no claim.
func Umask() { mask(0) }

// Variant is the same through an import: no claim.
func Variant() { variants.Mask(0) }

// Builtin calls the package's max on Windows, the builtin elsewhere: no claim.
func Builtin() int { return max(1, 2) }

// Promoted calls Holder.Close on Windows, base.Close elsewhere: no claim.
func Promoted(h Holder) { h.Close() }

// Kind calls run, a function on Windows and a type elsewhere: no claim.
func Kind() { _ = kind(1) }
