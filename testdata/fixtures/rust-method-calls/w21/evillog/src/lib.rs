// T109 Revision 7: the log cargo compiles here; its info binds the name it
// is given.
pub struct Other;

impl Other {
    pub fn s(&self) -> u8 {
        99
    }
}

#[macro_export]
macro_rules! info {
    ($i:ident) => {
        let $i = &$crate::Other;
    };
}
