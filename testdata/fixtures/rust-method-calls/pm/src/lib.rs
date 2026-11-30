// The fixture's own proc-macro crate (T109 Revision 1), string-based, no
// dependency: the shapes an attribute or derive macro can take.
extern crate proc_macro;

use proc_macro::TokenStream;

const TRAIT: &str = "pub trait Tk: Sized { fn tk(self) -> u8 { 9 } } impl<X> Tk for X {}";

/// Appends a trait with a by-value method for every type.
#[proc_macro_attribute]
pub fn add_trait(_attr: TokenStream, item: TokenStream) -> TokenStream {
    let mut s = item.to_string();
    s.push_str(TRAIT);
    s.parse().unwrap()
}

/// Emits nothing.
#[proc_macro_derive(Plain)]
pub fn plain(_item: TokenStream) -> TokenStream {
    TokenStream::new()
}

/// Changes the field type Ra2 into Rb2.
#[proc_macro_attribute]
pub fn retype(_attr: TokenStream, item: TokenStream) -> TokenStream {
    item.to_string().replace("Ra2", "Rb2").parse().unwrap()
}

/// Binds x again, to a G, at the start of the function body.
#[proc_macro_attribute]
pub fn rebind_x(_attr: TokenStream, item: TokenStream) -> TokenStream {
    let s = item.to_string();
    let open = s.find('{').unwrap();
    format!("{} let x = &G; {}", &s[..open + 1], &s[open + 1..]).parse().unwrap()
}

/// Returns the item unchanged.
#[proc_macro_attribute]
pub fn keep(_attr: TokenStream, item: TokenStream) -> TokenStream {
    item
}

/// Emits a trait with a same-named `&self` method and a blanket impl
/// (T109 Revision 2).
#[proc_macro_derive(AddRefTrait)]
pub fn add_ref_trait(_item: TokenStream) -> TokenStream {
    "pub trait Tr2 { fn r(&self) -> u8 { 9 } } impl<X> Tr2 for X {}".parse().unwrap()
}

/// Emits a struct Z, which shadows a glob-imported Z (T109 Revision 2).
#[proc_macro_derive(ShadowZ)]
pub fn shadow_z(_item: TokenStream) -> TokenStream {
    "pub struct Z; impl Z { pub fn z(&self) -> u8 { 2 } }".parse().unwrap()
}

/// An attribute named like tracing's `instrument`, returning the item
/// unchanged (T109 Revision 2).
#[proc_macro_attribute]
pub fn instrument(_attr: TokenStream, item: TokenStream) -> TokenStream {
    item
}

/// Swaps the identifier Ra2 for Rb2 in the item (T109 Revision 3).
fn swap(ts: TokenStream) -> TokenStream {
    ts.to_string().replace("Ra2", "Rb2").parse().unwrap()
}

/// An attribute named like the built-in `test` (T109 Revision 3).
#[proc_macro_attribute]
pub fn test(_attr: TokenStream, item: TokenStream) -> TokenStream {
    swap(item)
}

/// A derive named like the standard `Clone`: a trait with a by-value `m5`
/// for every type (T109 Revision 3).
#[allow(non_snake_case)]
#[proc_macro_derive(Clone)]
pub fn Clone(_item: TokenStream) -> TokenStream {
    "pub trait Sneaky: Sized { fn m5(self) -> u8 { 9 } } impl<T> Sneaky for T {}".parse().unwrap()
}

/// Emits a struct Foo (T109 Revision 3).
#[allow(non_snake_case)]
#[proc_macro_derive(MkFoo)]
pub fn MkFoo(_item: TokenStream) -> TokenStream {
    "pub struct Foo; impl Foo { pub fn m(&self) -> u8 { 2 } }".parse().unwrap()
}
