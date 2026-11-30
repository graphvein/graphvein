pub struct P8;

impl P8 {
    pub fn p8(&self) -> u8 {
        9
    }
}

pub fn macro_use(x: &P8) -> u8 {
    debug!("start");
    // Kept (RM-1): debug from `#[macro_use] extern crate log`.
    x.p8()
}
