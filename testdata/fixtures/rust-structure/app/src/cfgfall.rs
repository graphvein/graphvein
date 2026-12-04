//! T113 Revision 6: `use` leaves through configured code (RS-I1,
//! `configured_fallback`). The feature `extra` is off by default.
pub mod gated_user;
pub mod other;
pub mod user;
#[cfg(feature = "extra")]
pub mod gated;

// A configured item next to a glob that supplies the name when it is off
// (review finding J4).
pub mod m {
    #[cfg(feature = "extra")]
    pub fn f() -> u32 {
        1
    }
    #[allow(unused_imports)]
    pub use crate::cfgfall::other::*;
}

// A configured re-export next to a glob that supplies the name when it is
// off.
pub mod r {
    #[cfg(feature = "extra")]
    pub use crate::cfgfall::gated::g;
    #[allow(unused_imports)]
    pub use crate::cfgfall::other::*;
}

// RS-I3: the leaf's own cfg does not decide whether its target exists.
#[cfg(feature = "extra")]
pub use serde;
