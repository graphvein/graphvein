//! T097: a private module and a re-exported function with one name.
mod hidden;
mod nodes;
mod same;
pub(crate) mod kinds;
pub(crate) use nodes::hidden;
pub(crate) use same::same;
pub(crate) mod inner {
    // Inside `ns`, which sees its private module too.
    use super::hidden;
}
