use clap::{Parser, Subcommand};

#[derive(Parser)]
#[command(name = "a9")]
struct Cli {
    #[command(subcommand)]
    cmd: Cmd,
}

#[derive(Subcommand)]
enum Cmd {
    Log,
    Build,
}

fn level(c: &Cmd) {
    match c {
        Cmd::Log => log_setup(),
        _ => {}
    }
}

fn log_setup() {
    println!("ran log_setup");
}

fn build() {
    println!("ran build");
}

fn other() {
    println!("ran other");
}

fn main() {
    let cli = Cli::parse();
    level(&cli.cmd);
    match cli.cmd {
        Cmd::Build => build(),
        _ => other(),
    }
}
