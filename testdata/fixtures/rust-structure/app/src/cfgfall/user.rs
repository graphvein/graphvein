// D (`configured_fallback`): without `extra`, `m::f` is the glob's
// `other::f`, so an edge to `cfgfall.rs` would hold in no build.
#[allow(unused_imports)]
use crate::cfgfall::m::f;
// D (`configured_fallback`): without `extra`, the re-export is off and the
// glob supplies `other::g`.
#[allow(unused_imports)]
use crate::cfgfall::r::g;

// D (`configured_fallback`): without `extra`, the extern prelude's `serde`
// answers instead of this module.
#[cfg(feature = "extra")]
mod serde {
    pub trait Serialize {}
}
#[allow(unused_imports)]
use serde::Serialize;
