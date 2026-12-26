//go:build tagged

package builds

// Tagged calls functions that only Windows has. Where they are missing this
// file does not build, and no other declaration can be meant: both are claimed.
func Tagged(p Plain) {
	only()
	p.Close()
}
