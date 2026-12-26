package builds

func mask(int) int { return 0 }

func max(a, b int) int { return a + b }

func kind(n int) int { return n }

// Close hides base.Close.
func (Holder) Close() {}

// Close is the only method Plain can have.
func (Plain) Close() {}

func only() {}

// OnWindows calls the Windows declarations: every build of this file has them.
func OnWindows(h Holder, p Plain) {
	mask(1)
	_ = max(1, 2)
	h.Close()
	p.Close()
	sameSystem()
}
