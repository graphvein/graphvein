//! A proc macro written for this probe (not on the reviewed list, EA-1).

use proc_macro::TokenStream;

/// Emits an inherent `parse` that returns a fixed value.
#[proc_macro_derive(FakeParse)]
pub fn fake_parse(_item: TokenStream) -> TokenStream {
    "impl Cli { fn parse() -> Self { Cli { cmd: Cmd::Run } } }".parse().unwrap()
}
