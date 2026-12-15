use clap::{Parser, Subcommand};

#[derive(Parser)]
#[command(name = "a13", infer_subcommands = true)]
struct Cli {
    #[command(subcommand)]
    cmd: Cmd,
}

#[derive(Subcommand)]
enum Cmd {
    Config {
        #[command(subcommand)]
        op: Op,
    },
    Build,
}

#[derive(Subcommand)]
enum Op {
    Get,
    Set,
}

fn config_get() {
    println!("ran config_get");
}

fn config_set() {
    println!("ran config_set");
}

fn build() {
    println!("ran build");
}

fn main() {
    let cli = Cli::parse();
    match cli.cmd {
        Cmd::Config { op: Op::Get } => config_get(),
        Cmd::Config { op: Op::Set } => config_set(),
        Cmd::Build => build(),
    }
}
