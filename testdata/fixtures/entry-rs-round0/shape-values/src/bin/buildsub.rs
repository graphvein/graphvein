use clap::Command;

fn leave() {
    std::process::exit(0);
}

fn sub() -> Command {
    leave();
    Command::new("beta")
}

fn alpha() {
    println!("ran alpha");
}

fn beta() {
    println!("ran beta");
}

fn main() {
    let m = Command::new("buildsub")
        .subcommand(Command::new("alpha"))
        .subcommand(sub())
        .get_matches();
    match m.subcommand() {
        Some(("alpha", _)) => alpha(),
        Some(("beta", _)) => beta(),
        _ => {}
    }
}
