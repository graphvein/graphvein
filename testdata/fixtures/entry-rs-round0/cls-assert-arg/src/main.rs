use clap::{Parser, Subcommand};

#[derive(Parser)]
#[command(name = "assert-arg")]
struct Cli {
    #[arg(short = 'v', long)]
    verbose: bool,
    #[arg(short = 'v', long)]
    version_check: bool,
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
    let _ = (cli.verbose, cli.version_check);
    match cli.cmd {
        Cmd::Build => build(),
    }
}
