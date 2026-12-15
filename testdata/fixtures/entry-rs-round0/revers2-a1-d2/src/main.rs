use clap::{Parser, Subcommand};

#[derive(Parser)]
#[command(name = "d2")]
struct Cli {
    #[command(subcommand)]
    cmd: Cmd,
}

#[derive(Subcommand)]
enum Cmd {
    Build,
    Run,
}

fn saved() -> Option<Cli> {
    Some(Cli { cmd: Cmd::Run })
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
    let _ = &cli;
    if let Some(cli) = saved() {
        match cli.cmd {
            Cmd::Build => build(),
            Cmd::Run => run(),
        }
    }
}
