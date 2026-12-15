// Included into src/main.rs; also an integration-test target file.
#[cfg(not(test))]
fn trim(s: &mut S) {
    s.route_set.remove_route("b_two");
}
