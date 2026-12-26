package apart

// Nothing here imports muxowners, so no value here is its Apart.

func distance(v interface{ Get() *point }) {
	p := v.Get()
	p.Far, _ = 1, 2
}

type point struct{ Far int }
