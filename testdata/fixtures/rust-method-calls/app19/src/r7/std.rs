#![cfg(feature = "nope")]
pub mod string {
    pub struct String;

    impl String {
        pub fn capacity(&self) -> usize {
            3
        }
    }
}
