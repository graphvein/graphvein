// pm's `serde` attribute (named like serde's helper) on the module swaps
// Ra2 for Rb2 in it: the field below becomes an Rb2.
use pm::serde;

#[serde]
pub mod serde_mod {
    use serde::Serialize;

    #[derive(Serialize)]
    pub struct S {
        #[serde(skip)]
        pub f: crate::Ra2,
    }
}
