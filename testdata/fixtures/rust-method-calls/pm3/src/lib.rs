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

/// A derive named like clap's `Parser`, with clap's helper names: emits a
/// struct `Inner` whose `go` returns 9 (T113 Revision 1).
#[allow(non_snake_case)]
#[proc_macro_derive(Parser, attributes(command, arg))]
pub fn Parser(_item: TokenStream) -> TokenStream {
    "pub struct Inner; impl Inner { pub fn go(&self) -> u8 { 9 } }".parse().unwrap()
}

/// A derive named like serde's `Serialize`, with serde's helper name: emits
/// a struct `Inner` whose `go` returns 8 (T113 Revision 1).
#[allow(non_snake_case)]
#[proc_macro_derive(Serialize, attributes(serde))]
pub fn Serialize(_item: TokenStream) -> TokenStream {
    "pub struct Inner; impl Inner { pub fn go(&self) -> u8 { 8 } }".parse().unwrap()
}
