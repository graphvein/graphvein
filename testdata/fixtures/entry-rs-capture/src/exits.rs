// Exits and panics by name: process::exit, abort, exec, the panic family,
// assertions, unwrap and expect.
use std::os::unix::process::CommandExt;
use std::process;

fn exits(v: Option<u8>) {
    if v.is_none() {
        process::exit(2);
    }
    std::process::abort();
    panic!("boom {}", v.unwrap());
    unreachable!();
    todo!();
    unimplemented!("later");
    assert!(ok(), "message");
    assert_eq!(a(), b());
    debug_assert_ne!(c(), d());
    let x = v.expect("present");
    let err = std::process::Command::new("sh").exec();
    std::panic::panic_any(1);
    core::panic!("qualified");
}
