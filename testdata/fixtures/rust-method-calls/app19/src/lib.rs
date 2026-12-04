// T113 Revision 4: items, `use` declarations, modules, methods and fields
// under `#[cfg(..)]`. The package has no feature `nope`, so every
// `#[cfg(feature = "nope")]` is off; clap's and serde's derive features
// are on (rows DF-4 and DF-5). Every method returns its own number.
#[cfg(feature = "nope")]
#[macro_use]
extern crate log;

pub mod c1;
pub mod c2;
pub mod c3;
pub mod c4;
pub mod c5;
pub mod c6;
pub mod c7;
pub mod c8;
pub mod c9;
pub mod m1;
pub mod m2;
pub mod other;
pub mod p1;
pub mod p2;
pub mod r1;
pub mod r10;
pub mod r11;
pub mod r12;
pub mod r13;
pub mod r2;
pub mod r5;
pub mod r6;
pub mod r7;
pub mod r8;
pub mod r9;

// pm3's `Parser` and `Serialize` derives each emit a struct `Inner`.
pub mod shim {
    pub use pm3::{Parser, Serialize};
}

// A module `cli` re-exporting pm3's `Parser` (c6).
pub mod alt {
    pub mod cli {
        pub use crate::shim::Parser;
    }
}

// A module `cli8` re-exporting pm3's `Parser` (c8).
pub mod alt8 {
    pub mod cli8 {
        pub use crate::shim::Parser;
    }
}

// A re-export of clap's `Parser` under a cfg, next to a glob supplying
// pm3's (c7).
pub mod reex {
    #[cfg(feature = "nope")]
    pub use clap::Parser;
    pub use crate::shim::*;
}
