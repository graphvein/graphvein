use clap::Command;

mod env {
    pub fn args() -> Vec<String> {
        vec!["modstd".to_string(), "run".to_string()]
    }
}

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
    let m = Command::new("modstd")
        .subcommand(Command::new("build"))
        .subcommand(Command::new("run"))
        .get_matches_from(env::args());
    match m.subcommand() {
        Some(("build", _)) => build(),
        Some(("run", _)) => run(),
        _ => other(),
    }
}
