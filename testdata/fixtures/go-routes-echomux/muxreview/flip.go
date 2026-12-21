package muxreview

// Field writes in a file that holds no router call (no route gate): the
// route payload keeps none of them, the name-use index counts them (row
// RN-stores).

func flip(s *Flip) { s.FlipOne, s.FlipTwo = s.FlipTwo, s.FlipOne }

func share(a, b *ShareAPI) { b.ShareBase = a.ShareBase }
