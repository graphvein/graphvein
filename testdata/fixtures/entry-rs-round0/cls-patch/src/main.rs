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
    let m = Command::new("patched").subcommand(Command::new("build")).subcommand(Command::new("run")).get_matches();
    match m.subcommand() {
        Some(("build", _)) => build(),
        Some(("run", _)) => run(),
        _ => other(),
    }
}
