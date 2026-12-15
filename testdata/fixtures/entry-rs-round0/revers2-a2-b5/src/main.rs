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
    let m = Command::new("b5")
        .subcommand(Command::new("build"))
        .subcommand(Command::new("run"))
        .get_matches();
    if m.subcommand_matches("build").is_some() {
        other();
        return;
    }
    match m.subcommand() {
        Some(("build", _)) => build(),
        Some(("run", _)) => run(),
        _ => other(),
    }
}
