use clap::{Parser, Subcommand};

#[derive(Parser)]
#[command(name = "h1")]
struct Cli {
    #[command(subcommand)]
    cmd: Cmd,
}

#[derive(Subcommand)]
enum Cmd {
    Build,
    Run,
}

macro_rules! bind {
    ($n:ident) => {
        let $n = || other();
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
    bind!(build);
    match cli.cmd {
        Cmd::Build => build(),
        Cmd::Run => run(),
    }
}
