use clap::{Parser, Subcommand};

#[derive(Parser)]
#[command(name = "d8")]
struct Cli {
    #[command(subcommand)]
    cmd: Cmd,
}

#[derive(Subcommand)]
enum Cmd {
    Build,
    Run,
}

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
    let cli = Cli::parse_from(["d8", "run"]);
    match cli.cmd {
        Cmd::Build => build(),
        Cmd::Run => run(),
    }
}
