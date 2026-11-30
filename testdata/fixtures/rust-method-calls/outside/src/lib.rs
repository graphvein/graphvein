// T109 Revisions 3 and 4: a package the workspace excludes.
pub struct So;

impl So {
    pub fn so(&self) -> u8 {
        12
    }
}

pub fn own_lock(x: &So) -> u8 {
    insta::assert_snapshot!("a", @"a");
    // D (T109 Revision 4): the workspace excludes this package; cargo's
    // search past an excluding workspace is not modelled.
    x.so()
}
