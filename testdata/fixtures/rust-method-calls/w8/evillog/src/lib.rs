// T109 Revision 4: the log the workspace patches in; its info binds the
// name it is given.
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
