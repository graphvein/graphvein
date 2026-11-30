// T109 Revision 6: a cargo configuration the repository's ignore rules
// hide (the fixture's _gitignore, restored as .gitignore by the tests).
use log::info;

pub struct S;

impl S {
    pub fn s(&self) -> u8 {
        1
    }
}

pub fn f(x: &S) -> u8 {
    info!(x);
    // D: cargo reads the hidden configuration, whose paths override makes
    // it compile evillog.
    x.s()
}
