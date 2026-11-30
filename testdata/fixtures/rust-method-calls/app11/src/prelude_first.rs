// T109 Revision 3: the first segment of a followed `use` path that only
// the extern prelude supplies is not refused in a module with an item
// macro (a macro-expanded `evil` would make the `use` ambiguous, E0659).
use evil::Other;

macro_rules! nothing {
    () => {};
}

nothing!();

pub fn first(x: &Other) -> u8 {
    // Kept (RM-1): Other is evil's.
    x.u()
}
