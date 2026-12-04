// D (`macro_glob`): the macro's `f` (in `mglob.rs`) shadows the glob's
// `cfgfall/other.rs` `f`, so the edge to `cfgfall/other.rs` would be
// wrong.
#[allow(unused_imports)]
use crate::mglob::f;
// RS-I1: an item of the module, which no glob supplies.
#[allow(unused_imports)]
use crate::mglob::h;
