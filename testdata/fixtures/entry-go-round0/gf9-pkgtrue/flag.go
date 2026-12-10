package main

import "os"

// true holds whether ENTRY_FIXTURE_EXTRA is unset.
var true = os.Getenv("ENTRY_FIXTURE_EXTRA") == ""
