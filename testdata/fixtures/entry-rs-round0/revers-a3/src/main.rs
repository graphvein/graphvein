use clap::{Parser, Subcommand};

#[derive(Parser)]
#[command(name = "a3")]
struct Cli {
    #[command(subcommand)]
    cmd: Cmd,
}

#[derive(Subcommand)]
enum Cmd {
    #[command(hide = true, hide = false)]
    Shown,
    #[command(hide = false, hide = true)]
    Hidden,
}

fn shown() {
    println!("ran shown");
}

fn hidden() {
    println!("ran hidden");
}

fn main() {
    let cli = Cli::parse();
    match cli.cmd {
        Cmd::Shown => shown(),
        Cmd::Hidden => hidden(),
    }
}
