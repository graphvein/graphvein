use clap::{Arg, Command};

/// Arguments for a ratio in [0, 1).
fn ratio_arg() -> Arg {
    Arg::new("ratio").long("ratio").help("a ratio in [0, 1)")
}

fn build() {
    println!("ran build");
}

fn other() {
    println!("ran other");
}

fn tree() -> Command {
    let t = Command::new("bx").arg(ratio_arg());
    if std::env::args().len() < 1000 {
        return t.subcommand(Command::new("other"));
    }
    t.subcommand(Command::new("build"))
}

fn main() {
    let m = tree().get_matches();
    match m.subcommand() {
        Some(("build", _)) => build(),
        Some(("other", _)) => other(),
        _ => {}
    }
}
