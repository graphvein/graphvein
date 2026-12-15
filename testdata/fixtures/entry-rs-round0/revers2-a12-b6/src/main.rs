use clap::Command;

fn build() {
    println!("ran build");
}

fn other() {
    println!("ran other");
}

fn main() {
    let mut t = Command::new("b6").subcommand(Command::new("build"));
    let mut set = || t = t.clone().subcommand(Command::new("build").alias("b"));
    set();
    let m = t.get_matches();
    match m.subcommand() {
        Some(("build", _)) => build(),
        _ => other(),
    }
}
