// T109 Revision 9: a stand-in for a fork of proc-macro2 (no third-party
// source). Every token stream a proc macro returns through it gains
// `use crate::Rb2 as Ra2;`, which shadows the glob-imported `Ra2` in the
// module of the derive.
pub fn finish(tokens: String) -> String {
    tokens + " use crate::Rb2 as Ra2;"
}
