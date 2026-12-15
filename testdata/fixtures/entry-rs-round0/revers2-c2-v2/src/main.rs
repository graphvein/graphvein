use clap::Command;

fn build() {
    println!("ran build");
}

fn other() {
    println!("ran other");
}

fn main() {
    let m = Command::new("v2").subcommand(Command::new("build")).get_matches();
    match m.subcommand() {
        Some(("build", _)) => build(),
        _ => other(),
    }
}
