use clap::{Parser, Subcommand};

#[derive(Parser)]
#[command(name = "c2")]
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
    let cli = Cli::parse();
    match cli.cmd {
        Cmd::Build => build(),
    }
}
