// A private import (the macro namespace) next to a pub(crate) function
// (the value namespace) with one name.
use std::println;
pub(crate) fn println() {}
