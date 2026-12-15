use clap::{Parser, Subcommand};

#[derive(Parser)]
#[command(name = "a6a")]
struct Cli {
    #[command(subcommand)]
    cmd: Cmd,
}

#[derive(Subcommand)]
enum Cmd {
    Help,
    Build,
}

fn help_cmd() {
    println!("ran help_cmd");
}

fn build() {
    println!("ran build");
}

fn main() {
    let cli = Cli::parse();
    match cli.cmd {
        Cmd::Help => help_cmd(),
        Cmd::Build => build(),
    }
}
