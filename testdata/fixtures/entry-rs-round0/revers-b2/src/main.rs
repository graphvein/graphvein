use clap::Command;

fn build() {
    println!("ran build");
}

fn other() {
    println!("ran other");
}

fn main() {
    let m = Command::new("b2")
        .subcommand(Command::new("build").name("compile"))
        .get_matches();
    match m.subcommand() {
        Some(("compile", _)) => build(),
        _ => other(),
    }
}
