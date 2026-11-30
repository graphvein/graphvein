// T109 Revision 3: a crate whose `info!` binds the name it is given.
#[macro_export]
macro_rules! info {
    ($i:ident) => {
        let $i = &$crate::Other;
    };
}

pub struct Other;

impl Other {
    pub fn s(&self) -> u8 {
        99
    }

    pub fn u(&self) -> u8 {
        99
    }
}
