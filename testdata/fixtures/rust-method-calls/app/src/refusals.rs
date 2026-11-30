use crate::model::{Counter, Doc, Page};
use crate::shapes::Square;

pub struct Wrapper<T> {
    pub inner: T,
    pub page: Page,
}

pub struct Twice;

impl Twice {
    pub fn go(&self) {}
}

#[cfg(unix)]
impl Twice {
    pub fn again(&self) {}
}

#[cfg(not(unix))]
impl Twice {
    pub fn again(&self) {}
}

pub fn generic<T: Clone>(t: &T, w: &Wrapper<T>) -> usize {
    // D: a generic parameter; a field of a generic type.
    let _ = t.clone();
    let _ = w.inner.clone();
    w.page.number_ref()
}

pub fn boxed(b: Box<Doc>, m: &mut Doc) -> usize {
    // D: a deref step; &mut receiver of a &self method.
    b.title_len() + m.title_len()
}

pub fn shadowed(d: &Doc) -> usize {
    let d = Doc::new("again");
    // D: the name is bound twice.
    d.title_len()
}

pub fn pattern(opt: Option<Doc>) -> usize {
    if let Some(doc) = opt {
        // D: a pattern binding.
        return doc.title_len();
    }
    0
}

pub fn items(c: &mut Counter) -> usize {
    struct Local;
    let _ = Local;
    // D: the function declares a block item.
    c.peek()
}

pub fn several(t: &Twice) {
    // RM-1 for go; D for again (two inherent methods, cfg alternatives).
    t.go();
    t.again();
}

pub fn private(s: &Square) -> u32 {
    // D: Square::secret is private to crate::shapes.
    s.secret()
}

pub fn wrong_form(s: &Square) {
    let _ = s;
}

pub fn closure_shadow(d: &Doc) -> usize {
    let f = |d: &Doc| d.title_len();
    // D: d is bound twice (closure parameter).
    f(d) + d.title_len()
}

pub fn std_name(p: Page) -> usize {
    let q = p;
    // D: let y = x is no row.
    q.number_ref()
}
