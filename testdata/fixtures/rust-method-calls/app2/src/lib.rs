// T109 Revision 1: `#[macro_use] extern crate`, a crate-local
// `macro_rules!` of a reviewed name, and attribute and derive macros.
#[macro_use]
extern crate log;

pub mod attrs;
pub mod derives;
pub mod fn_attrs;
pub mod helpers;
pub mod local_rules;
pub mod rev3;
pub mod rev3_derive;
pub mod via_glob;
pub mod via_macro_use;

// T109 Revision 4.
pub mod rev4_derive;
pub mod rev4_tools;
