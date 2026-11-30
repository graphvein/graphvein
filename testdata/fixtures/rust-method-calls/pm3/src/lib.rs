// T109 Revision 4: attributes named like `derive` and like a tool's, each
// turning the identifier Ra2 into Rb2.
extern crate proc_macro;

use proc_macro::TokenStream;

fn swap(ts: TokenStream) -> TokenStream {
    ts.to_string().replace("Ra2", "Rb2").parse().unwrap()
}

/// An attribute named like the built-in `derive`.
#[proc_macro_attribute]
pub fn derive(_attr: TokenStream, item: TokenStream) -> TokenStream {
    swap(item)
}

/// An attribute a module named like a tool attribute prefix re-exports.
#[proc_macro_attribute]
pub fn skip(_attr: TokenStream, item: TokenStream) -> TokenStream {
    swap(item)
}
