use clap::{Parser, Subcommand};

#[derive(Parser)]
struct Cli {
    #[command(subcommand)]
    cmd: Cmd,
}

#[derive(Subcommand)]
enum Cmd {
    Alpha,
    Beta,
}

fn alpha() {
    println!("ran alpha");
}

fn beta() {
    println!("ran beta");
}

#[tokio::main]
async fn run() {
    let cli = Cli::parse();
    match cli.cmd {
        Cmd::Alpha => alpha(),
        Cmd::Beta => beta(),
    }
}

#[tokio::main]
async fn main() {
    run();
}
