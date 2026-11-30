// T109 Revision 3: a standard derive name that a `use` binds to another
// derive (a file of its own: a glob import elsewhere would refuse RM-2).

pub mod shadowed_derive {
    use pm::Clone;

    pub struct S {}

    impl S {
        pub fn m5(&self) -> u8 {
            1
        }
    }

    #[derive(Clone)]
    pub struct Z;

    pub fn autoref() -> u8 {
        let s = S {};
        // D: `Clone` here is pm's derive (it adds a by-value m5 for every
        // type, which comes first).
        s.m5()
    }
}
