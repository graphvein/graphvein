package mid

import "example.test/replaced/lib"

type Holder struct{ lib.Store }

func Open() *lib.Store { return lib.New() }
