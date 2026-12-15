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
    let t = Command::new("b2").subcommand(Command::new("build")).subcommand(Command::new("run"));
    let m = t.mut_subcommand("build", |c| c.name("zzz")).get_matches();
    match m.subcommand() {
        Some(("zzz", _)) => build(),
        Some(("run", _)) => run(),
        _ => other(),
    }
}
