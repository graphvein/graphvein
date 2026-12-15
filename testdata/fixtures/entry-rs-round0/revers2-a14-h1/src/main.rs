use clap::{Parser, Subcommand};

#[derive(Parser)]
#[command(name = "h1", help_template = "{usage}\n{flags}")]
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
