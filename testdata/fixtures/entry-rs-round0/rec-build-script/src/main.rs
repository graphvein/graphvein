mod cli;

use clap::Parser;

fn build() {
    println!("ran build");
}

fn run() {
    println!("ran run");
}

fn main() {
    let cli = cli::Cli::parse();
    match cli.cmd {
        cli::Cmd::Build => build(),
        cli::Cmd::Run => run(),
    }
}
