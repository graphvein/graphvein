// T109 Revision 3: a glob of a table crate next to the `#[macro_use]`
// form passes that crate's version check.
#[macro_use]
extern crate log;

pub mod globbed;
pub mod plain;
