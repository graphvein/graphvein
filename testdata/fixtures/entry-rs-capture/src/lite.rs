// No gate: a lite record. A bare macro name keeps no tokens here.
pub fn helper(v: &[u8]) -> usize {
    let n = v.len();
    local_macro!(n);
    log::debug!("{}", n);
    n
}
