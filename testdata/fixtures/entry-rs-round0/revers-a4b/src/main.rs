#[cfg(feature = "full")]
mod extra;

use clap::{Parser, Subcommand};

#[derive(Parser)]
#[command(name = "a4b")]
struct Cli {
    #[command(subcommand)]
    cmd: Cmd,
}

#[derive(Subcommand)]
enum Cmd {
    Build,
}

fn build() {
    println!("ran build");
}

fn main() {
    #[cfg(feature = "full")]
    extra::run();
    let cli = Cli::parse();
    match cli.cmd {
        Cmd::Build => build(),
    }
}
