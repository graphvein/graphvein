package builds

func (Holder) Close() {}

func min(a, b int) base { return base{} }

func OnWindows(h Holder) {
	h.Close()
	min(1, 2).Close()
}
