use clap::Command;

fn build() {
    println!("ran build");
}

fn run() {
    println!("ran run");
}

fn other() {
    println!("ran other");
}

fn main() {
    let m = Command::new("b4")
        .subcommand(Command::new("build"))
        .subcommand(Command::new("run"))
        .get_matches_from(["b4", "run"]);
    match m.subcommand() {
        Some(("build", _)) => build(),
        Some(("run", _)) => run(),
        _ => other(),
    }
}
