pub mod model;
pub mod shapes;
pub mod blanket;
pub mod refusals;

use model::{Counter, Doc, Page};

// RM-T2 + RM-1: parameters of every form, exact self parameter.
pub fn params(d: &Doc, c: &mut Counter, p: Page) -> usize {
    c.bump();
    let n = p.into_number();
    d.title_len() + n
}

// RM-T4 + RM-T6 + RM-2: a constructor's declared return type, autoref.
pub fn local_ctor() -> usize {
    let doc = Doc::new("x");
    doc.title_len()
}

// RM-T3 + RM-1 and RM-2.
pub fn annotated(src: &Doc) -> usize {
    let r: &Doc = src;
    let owned: Doc = Doc::new("y");
    r.title_len() + owned.title_len()
}

// RM-T5: a struct literal.
pub fn literal() -> usize {
    Page { number: 3 }.into_number()
}

// RM-T7: a chain through declared return types.
pub fn chain(d: &Doc) -> usize {
    d.first_page().into_number() + Doc::new("z").cover().number_ref()
}

// RM-T8: declared field types.
pub fn fields(d: &Doc) -> usize {
    d.cover.number_ref() + d.counter.peek()
}

// T109 review shapes.
pub mod review;
pub mod review_glob;
pub mod review_macro;

// T109 Revision 1.
pub mod review_macros;
