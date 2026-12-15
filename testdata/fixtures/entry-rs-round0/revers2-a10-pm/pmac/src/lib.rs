//! A proc macro written for this probe (not on the reviewed list, EA-1).

use proc_macro::TokenStream;

/// Names the first variant `zzz`.
#[proc_macro_attribute]
pub fn shout(_attr: TokenStream, item: TokenStream) -> TokenStream {
    item.to_string()
        .replacen("Build", "#[command(name = \"zzz\")] Build", 1)
        .parse()
        .unwrap()
}
