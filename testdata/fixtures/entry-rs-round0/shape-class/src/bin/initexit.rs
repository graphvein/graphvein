use clap::{Parser, Subcommand};

#[derive(Parser)]
struct Cli {
    #[command(subcommand)]
    cmd: Cmd,
}

#[derive(Subcommand)]
enum Cmd {
    Alpha,
}

fn alpha() {
    println!("ran alpha");
}

fn init() {
    finish();
}

fn finish() {
    std::process::exit(0);
}

fn main() {
    init();
    let cli = Cli::parse();
    match cli.cmd {
        Cmd::Alpha => alpha(),
    }
}
