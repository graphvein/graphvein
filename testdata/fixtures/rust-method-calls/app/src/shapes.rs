// RM-2 refused: a trait of the scanned code declares `area`, and its
// by-value method comes first in rustc's probe for an owned receiver.
pub trait Measure {
    fn area(self) -> u32;
}

pub struct Square(pub u32);

impl Square {
    pub fn area(&self) -> u32 {
        self.0 * self.0
    }

    fn secret(&self) -> u32 {
        self.0
    }

    pub fn grow(&mut self) {
        self.0 += 1;
    }
}

impl Measure for Square {
    fn area(self) -> u32 {
        0
    }
}

pub fn owned_area() -> u32 {
    let s = Square(2);
    // D: the trait method Measure::area is the one rustc picks.
    s.area()
}

pub fn borrowed_area(s: &Square) -> u32 {
    // RM-1: &Square finds the inherent &self method first.
    s.area() + s.secret()
}
