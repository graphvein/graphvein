use clap::Command;

fn build() {
    println!("ran build");
}

fn other() {
    println!("ran other");
}

fn tree() -> Command {
    if std::env::args().len() < 1000 {
        return Command::new("b3").subcommand(Command::new("other"));
    }
    Command::new("b3").subcommand(Command::new("build"))
}

fn main() {
    let m = tree().get_matches();
    match m.subcommand() {
        Some(("build", _)) => build(),
        Some(("other", _)) => other(),
        _ => {}
    }
}
