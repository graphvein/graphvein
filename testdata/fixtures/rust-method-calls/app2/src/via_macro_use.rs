pub struct Mu;

impl Mu {
    pub fn mu(&self) -> u8 {
        51
    }
}

pub fn bare(x: &Mu) -> u8 {
    debug!("start");
    // Kept (RM-1): debug comes from `#[macro_use] extern crate log`.
    x.mu()
}
