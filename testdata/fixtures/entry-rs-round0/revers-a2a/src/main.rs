use clap::{Parser, Subcommand};

#[derive(Parser)]
#[command(name = "a2a")]
struct Cli {
    #[command(subcommand)]
    cmd: Cmd,
}

#[derive(Subcommand)]
#[command(subcommand_required = false)]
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
