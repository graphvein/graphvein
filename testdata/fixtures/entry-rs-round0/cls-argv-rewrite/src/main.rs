use clap::{Parser, Subcommand};

#[derive(Parser)]
#[command(name = "rewrite")]
struct Cli {
    #[command(subcommand)]
    cmd: Cmd,
}

#[derive(Subcommand)]
enum Cmd {
    Build,
    Run,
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
    let mut args: Vec<String> = std::env::args().collect();
    if args.len() > 1 {
        args[1] = "run".to_string();
    }
    let cli = Cli::parse_from(args);
    match cli.cmd {
        Cmd::Build => build(),
        Cmd::Run => run(),
    }
}
