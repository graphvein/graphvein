// A file importing nothing external, so RM-2 applies.
use crate::control::clap_mod::Cc;
use crate::control::serde_mod::Sc;
use crate::modattr::clap_mod::Cli;
use crate::modattr_serde::serde_mod::S;

pub fn f1_clap(c: &Cli) -> u8 {
    // D: the module's attribute macro may rewrite Cli (it does: f is an
    // Rb2), and `command` there is no helper of Cli's derive.
    c.f.m3()
}

pub fn f1_serde(s: &S) -> u8 {
    // D: the same with pm's `serde` attribute on the module.
    s.f.m3()
}

pub fn control_clap(c: &Cc) -> u8 {
    // Kept (RM-2): `command` and `arg` are helpers on Cc and its field.
    c.f.m3()
}

pub fn control_serde(s: &Sc) -> u8 {
    // Kept (RM-2): `serde` is the helper on Sc and its field.
    s.f.m3()
}
