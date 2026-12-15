//! A proc macro written for this probe (not on the reviewed list, EA-1).

use proc_macro::TokenStream;

/// Renames the method `b_two` to `b_renamed`.
#[proc_macro_attribute]
pub fn rename_b(_attr: TokenStream, item: TokenStream) -> TokenStream {
    item.to_string().replace("fn b_two", "fn b_renamed").parse().unwrap()
}
