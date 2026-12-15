use clap::Command;

fn build() {
    println!("ran build");
}

fn other() {
    println!("ran other");
}

fn main() {
    let mut m = Command::new("b2").subcommand(Command::new("build")).get_matches();
    let _ = m.remove_subcommand();
    match m.subcommand() {
        Some(("build", _)) => build(),
        _ => other(),
    }
}
