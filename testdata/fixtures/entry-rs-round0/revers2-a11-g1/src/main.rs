use clap::{Parser, Subcommand};

#[derive(Parser)]
#[command(name = "g1")]
#[group(required = true)]
struct Cli {
    #[arg(long)]
    level: Option<String>,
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
    let _ = cli.level;
    match cli.cmd {
        Cmd::Build => build(),
    }
}
