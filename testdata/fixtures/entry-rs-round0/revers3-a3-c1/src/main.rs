use clap::{Parser, Subcommand};

#[derive(Parser)]
#[command(name = "c1")]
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
    let cli = Cli::parse();
    match cfg!(feature = "x") {
        true => other(),
        false => match cli.cmd {
            Cmd::Build => build(),
            Cmd::Run => run(),
        },
    }
}
