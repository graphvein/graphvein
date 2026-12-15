use clap::{Parser, Subcommand};

#[derive(Parser)]
#[command(name = "a7")]
struct Cli {
    #[command(subcommand)]
    cmd: Cmd,
}

#[derive(Subcommand)]
enum Cmd {
    Config {
        #[command(subcommand)]
        op: ConfigOp,
    },
    Run {
        #[arg(long)]
        fast: bool,
    },
}

#[derive(Subcommand)]
enum ConfigOp {
    Get,
    Set,
}

fn config_get() {
    println!("ran config_get");
}

fn fast_run() {
    println!("ran fast_run");
}

fn other() {
    println!("ran other");
}

fn main() {
    let cli = Cli::parse();
    match cli.cmd {
        Cmd::Config { op: ConfigOp::Get } => config_get(),
        Cmd::Run { fast: true } => fast_run(),
        _ => other(),
    }
}
