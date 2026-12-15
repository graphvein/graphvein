//! A production module named `tests` (no `#[cfg(test)]`).

use clap::{Parser, Subcommand};

#[derive(Parser)]
#[command(name = "t1")]
pub(crate) struct Cli {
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

pub fn entry() {
    let cli = Cli::parse();
    match cli.cmd {
        Cmd::Build => build(),
        Cmd::Run => run(),
    }
}
