use clap::{Parser, Subcommand};

#[derive(Parser)]
#[command(name = "d10")]
struct Cli {
    #[command(subcommand)]
    cmd: Cmd,
}

#[derive(Subcommand)]
enum Cmd {
    Build,
    Run,
}

macro_rules! saved {
    ($c:ident) => {
        let $c = Cli { cmd: Cmd::Run };
    };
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
    saved!(cli);
    match cli.cmd {
        Cmd::Build => build(),
        Cmd::Run => run(),
    }
}
