use clap::Command;

fn build() {
    println!("ran build");
}

fn other() {
    println!("ran other");
}

fn main() {
    let m = Command::new("selfalias")
        .subcommand(Command::new("build").alias("build"))
        .subcommand(Command::new("run").alias("r").alias("r"))
        .get_matches();
    match m.subcommand() {
        Some(("build", _)) => build(),
        _ => other(),
    }
}
