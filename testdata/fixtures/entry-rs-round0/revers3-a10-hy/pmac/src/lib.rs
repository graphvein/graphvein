//! A proc macro written for this probe (not on the reviewed list, EA-1).

use proc_macro::TokenStream;

/// Binds `cli` again at the call site (call-site hygiene).
#[proc_macro]
pub fn reload(_input: TokenStream) -> TokenStream {
    "let cli = Cli { cmd: Cmd::Run };".parse().unwrap()
}
