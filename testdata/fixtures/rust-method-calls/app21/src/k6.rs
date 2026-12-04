// Review finding K6: `self.m()` claims only when the method's self form
// equals the receiver's, or for an owned `self` and a `&self` method
// under RM-2's conditions.
#[derive(Clone, Copy)]
pub struct S6;

impl S6 {
    pub fn k6m(self) -> u32 {
        1
    }

    pub fn call(&self) -> u32 {
        // D: `<&S6 as TrK6>::k6m` matches the first step `&S6` (2).
        self.k6m()
    }
}

pub trait TrK6 {
    fn k6m(self) -> u32;
}

impl TrK6 for &S6 {
    fn k6m(self) -> u32 {
        2
    }
}

#[derive(Clone, Copy)]
pub struct S6b(pub u32);

#[allow(clippy::should_implement_trait)]
impl S6b {
    pub fn clone(self) -> u32 {
        1
    }

    pub fn call(&self) -> u32 {
        // D: `<&S6b as Clone>::clone` by autoref of `&S6b` (2).
        let c = self.clone();
        if std::any::type_name_of_val(&c) == "u32" {
            1
        } else {
            2
        }
    }
}

pub struct K6;

impl K6 {
    pub fn k6r(&self) -> u32 {
        1
    }

    pub fn same(&self) -> u32 {
        // RM-E1: `&self` calls a `&self` method (1).
        self.k6r()
    }

    pub fn owned(self) -> u32 {
        // RM-E1: an owned `self` calls a `&self` method under RM-2's
        // conditions (1).
        self.k6r()
    }

    pub fn from_mut(&mut self) -> u32 {
        // D: `&mut self` calls a `&self` method; a trait method of
        // `&mut K6` would come first (1).
        self.k6r()
    }
}
