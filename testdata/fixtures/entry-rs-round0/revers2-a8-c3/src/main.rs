use clap::{Parser, Subcommand};

#[derive(Parser)]
#[command(name = "c3")]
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
    let cli = Cli::parse();
    #[cfg(feature = "x")]
    match cli.cmd {
        Cmd::Build => build(),
        Cmd::Run => run(),
    }
    #[cfg(not(feature = "x"))]
    {
        let _ = cli;
        other();
    }
}
