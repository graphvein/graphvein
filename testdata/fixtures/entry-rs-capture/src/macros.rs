// Macros: macro_rules definitions and invocations, std macros, a reviewed
// external macro, unread macros, attribute macros, derives outside the
// standard library, include!, cfg! and cfg attributes on statements, arms
// and parameters.
use clap::Parser;

macro_rules! sub {
    ($n:ident) => { Command::new(stringify!($n)) };
}

#[derive(Parser, serde::Serialize, Clone)]
#[some_crate::attr_macro]
struct Opts {}

fn macros(#[cfg(unix)] p: u8) {
    let a = sub!(run);
    let v = vec![sub!(build), Command::new("x")];
    println!("{} {}", a.get_name(), v.len());
    log::info!("started {}", a.get_name());
    my_proc!(a, v);
    other_crate::make!(a);
    let s = format!("{a:?}");
    if cfg!(feature = "x") {
        configured();
    }
    #[cfg(debug_assertions)]
    debug_only();
    #[cfg_attr(test, allow(unused))]
    let x = 1;
    match x {
        #[cfg(unix)]
        1 => unix(),
        _ => {}
    }
    include!(concat!(env!("OUT_DIR"), "/gen.rs"));
    let e = matches!(x, 1 | 2);
    thread_local! { static T: u8 = 1; }
}

#[tokio::main]
async fn main() {}
