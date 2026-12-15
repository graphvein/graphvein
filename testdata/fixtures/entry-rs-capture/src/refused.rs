// Refused kinds: an unsafe block, a union, and an unread proc macro.
use clap::Command;

fn refused() {
    let p = unsafe { raw() };
    proc_macro_call!(Command::new("x"));
    let g = gen { yield 1; };
    let t: Result<u8, E> = try { f()? };
}

union U { a: u8 }
