use clap::{Parser, Subcommand};

#[derive(Parser)]
#[command(name = "a1")]
struct Cli {
    #[command(subcommand)]
    cmd: Cmd,
}

#[derive(Subcommand)]
enum Cmd {
    Build,
    Run,
}

type Alias = Cli;

impl Alias {
    fn parse() -> Cli {
        Cli { cmd: Cmd::Run }
    }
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

fn main() {
    let cli = Cli::parse();
    match cli.cmd {
        Cmd::Build => build(),
        Cmd::Run => run(),
    }
}
