//! A proc macro written for this probe (not on the reviewed list, EA-1).

use proc_macro::TokenStream;

/// Replaces every `build` identifier in the item by `run`.
#[proc_macro_attribute]
pub fn swap(_attr: TokenStream, item: TokenStream) -> TokenStream {
    item.to_string().replace("build", "run").parse().unwrap()
}
