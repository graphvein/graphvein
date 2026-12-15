use clap::{Parser, Subcommand};

#[derive(Parser)]
#[command(name = "d3")]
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
    if let Cmd::Build = cli.cmd {
        other();
        return;
    }
    match cli.cmd {
        Cmd::Build => build(),
        Cmd::Run => run(),
    }
}
