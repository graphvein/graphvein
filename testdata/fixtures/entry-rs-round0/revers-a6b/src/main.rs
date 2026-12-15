use clap::Command;

fn help_cmd() {
    println!("ran help_cmd");
}

fn build() {
    println!("ran build");
}

fn other() {
    println!("ran other");
}

fn main() {
    let m = Command::new("a6b")
        .subcommand(Command::new("help"))
        .subcommand(Command::new("build"))
        .get_matches();
    match m.subcommand() {
        Some(("help", _)) => help_cmd(),
        Some(("build", _)) => build(),
        _ => other(),
    }
}
