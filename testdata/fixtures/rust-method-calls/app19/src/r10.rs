// A configured impl block: without it, the call reaches the trait method.
pub trait Go10 {
    fn g10(&self) -> u8;
}

pub struct Foo10;

impl Go10 for Foo10 {
    fn g10(&self) -> u8 {
        1
    }
}

#[cfg(feature = "nope")]
impl Foo10 {
    pub fn g10(&self) -> u8 {
        3
    }
}

pub fn call(f: &Foo10) -> u8 {
    // D: the impl carries a cfg (1 without `nope`).
    f.g10()
}
