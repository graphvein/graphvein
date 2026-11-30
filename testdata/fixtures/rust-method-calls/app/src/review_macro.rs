// T109: an item macro at module level declares a trait with a blanket impl
// whose by-value method comes before the autoref inherent one.

macro_rules! make_trait {
    () => {
        pub trait Tk: Sized {
            fn tk(self) -> u8 {
                9
            }
        }
        impl<X> Tk for X {}
    };
}

make_trait!();

pub struct L;

impl L {
    pub fn tk(&self) -> u8 {
        1
    }

    pub fn own(&self) -> u8 {
        2
    }
}

pub fn autoref(l: L) -> u8 {
    // D: RM-2 is refused in a module with a non-standard item macro.
    l.tk()
}

pub fn exact(l: &L) -> u8 {
    // Kept (RM-1): inherent methods of the exact form come first.
    l.own()
}
