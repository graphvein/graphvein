// Review finding K4: an inherent associated const and an enum variant are
// candidates of `Type::name`.
pub struct S4;

fn one() -> u32 {
    1
}

#[allow(non_upper_case_globals)]
impl S4 {
    pub const k4m: fn() -> u32 = one;
}

pub trait TrK4 {
    fn k4m() -> u32;
    fn k4n() -> u32;
}

impl TrK4 for S4 {
    fn k4m() -> u32 {
        2
    }

    fn k4n() -> u32 {
        2
    }
}

pub fn call() -> u32 {
    // D: the inherent const `k4m` of fn-pointer type (1).
    S4::k4m()
}

pub struct T4;

#[allow(non_upper_case_globals)]
impl T4 {
    pub const k4n: u32 = 1;
}

impl TrK4 for T4 {
    fn k4m() -> u32 {
        2
    }

    fn k4n() -> u32 {
        2
    }
}

pub fn call_other() -> u32 {
    // D: an inherent const `k4n` of another type refuses the name (2).
    S4::k4n() + T4::k4n - 1
}

pub enum E4 {
    K4a(u32),
}

#[allow(non_snake_case)]
impl E4 {
    pub fn K4a(_x: u32) -> u32 {
        1
    }

    pub fn inner() -> u32 {
        // D: `Self::K4a` is the variant too (2).
        let v = Self::K4a(5);
        if std::any::type_name_of_val(&v).ends_with("E4") {
            2
        } else {
            1
        }
    }
}

pub fn call_variant() -> u32 {
    // D: `E4::K4a` is the variant constructor (2).
    let v = E4::K4a(5);
    if std::any::type_name_of_val(&v).ends_with("E4") {
        2
    } else {
        1
    }
}
