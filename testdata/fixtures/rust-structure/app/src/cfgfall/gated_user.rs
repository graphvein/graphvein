// RS-I1: the configured module `gated` has no candidate that could replace
// it (a build without it does not compile), so the edge stays.
#[cfg(feature = "extra")]
#[allow(unused_imports)]
use crate::cfgfall::gated::h;
// RS-I3: `cfgfall`'s configured re-export of `serde` is read by a path
// that is no lexical first segment, so no prelude can replace it.
#[cfg(feature = "extra")]
#[allow(unused_imports)]
use crate::cfgfall::serde::Serialize;
