package calls

import (
	"strings"

	"example.test/calls/named"
	"example.test/calls/named/v2"
	short "example.test/calls/sub"
	"example.test/other"
)

func Values2(b strings.Builder, o other.Thing) {
	b.Len()
	strings.NewReader("a").Len()
	o.Do()
}

func Named2(c short.Store) {
	clause.New().Work()
	second2.New().Work()
	short.Open().Load()
	c.Part.Work()
}

func OtherModule() {
	other.New().Do()
	other.New()
}
