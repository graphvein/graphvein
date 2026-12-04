// T113 Revision 2 (review finding G2): a local crate with clap's version
// and a `derive` feature, inherited under the workspace key `x`. Its
// `Parser` derive emits a struct `Inner` whose `go` returns 7.
extern crate proc_macro;

use proc_macro::TokenStream;

#[allow(non_snake_case)]
#[proc_macro_derive(Parser)]
pub fn Parser(_item: TokenStream) -> TokenStream {
    "pub struct Inner; impl Inner { pub fn go(&self) -> u8 { 7 } }".parse().unwrap()
}
