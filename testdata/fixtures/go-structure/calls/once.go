package calls

import "sync"

// single is built once; Once calls A.Run on what it returns (GS-T7).
var single = sync.OnceValue(func() A { return A{} })

func Once() { single().Run() }
