//! T097: imports of `ns` names from outside `ns`.
pub(crate) use crate::ns::hidden;
pub(crate) use crate::ns::same;
pub(crate) use vend_kit::Kit;
pub(crate) use crate::ns::kinds::println;
mod chain {
    use crate::nsuse::hidden;
}
