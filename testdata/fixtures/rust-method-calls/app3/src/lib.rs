// T109 Revision 1: a macro in a trait body declares a by-value method of a
// blanket-implemented trait.

macro_rules! by_value {
    () => {
        fn tk(self) -> u8
        where
            Self: Sized,
        {
            9
        }
    };
}

pub trait Tk {
    by_value!();
}

impl<X> Tk for X {}

pub struct L;

impl L {
    pub fn tk(&self) -> u8 {
        1
    }
}

pub fn autoref(l: L) -> u8 {
    // D: RM-2 is refused in a crate with a trait holding a macro.
    l.tk()
}

pub fn exact(l: &L) -> u8 {
    // Kept (RM-1): the inherent method takes the receiver as it is.
    l.tk()
}
