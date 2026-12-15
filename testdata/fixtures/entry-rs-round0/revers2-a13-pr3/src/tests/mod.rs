//! A production module named `tests` (no `#[cfg(test)]`).

pub fn trim(s: &mut super::S) {
    s.route_set.remove_route("b_two");
}
