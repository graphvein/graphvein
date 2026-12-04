// An impl in a configured module: without it, the call reaches the trait
// method.
pub trait Go11 {
    fn g11(&self) -> u8;
}

pub struct Foo11;

impl Go11 for Foo11 {
    fn g11(&self) -> u8 {
        1
    }
}

#[cfg(feature = "nope")]
mod imp {
    impl super::Foo11 {
        pub fn g11(&self) -> u8 {
            3
        }
    }
}

#[cfg(test)]
mod tests {
    impl super::Foo11 {
        pub fn tested(&self) -> u8 {
            5
        }
    }

    pub fn inside(f: &super::Foo11) -> u8 {
        // Kept (RM-1): the configured module encloses the call (5).
        f.tested()
    }
}

pub fn call(f: &Foo11) -> u8 {
    // D: the impl lies in a configured module (1 without `nope`).
    f.g11()
}
