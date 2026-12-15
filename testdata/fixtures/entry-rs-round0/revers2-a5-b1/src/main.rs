use clap::Command;

fn build() {
    println!("ran build");
}

fn tool_build() {
    println!("ran tool_build");
}

fn other() {
    println!("ran other");
}

fn main() {
    let m = Command::new("b1")
        .subcommand(Command::new("tool").subcommand(Command::new("build")))
        .subcommand(Command::new("build"))
        .get_matches();
    let m = match m.subcommand_matches("tool") {
        Some(t) => t.clone(),
        None => m,
    };
    match m.subcommand() {
        Some(("build", _)) => build(),
        Some(("tool", t)) => match t.subcommand() {
            Some(("build", _)) => tool_build(),
            _ => other(),
        },
        _ => other(),
    }
}
