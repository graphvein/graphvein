use clap::{Parser, Subcommand};

#[derive(Parser)]
struct Cli {
    #[command(subcommand)]
    cmd: Cmd,
}

#[derive(Subcommand)]
enum Cmd {
    Alpha,
    Beta,
}

fn alpha() {
    println!("ran alpha");
}

fn beta() {
    println!("ran beta");
}

fn main() {
    let big = [0u8; 268435456];
    let cli = Cli::parse();
    match cli.cmd {
        Cmd::Alpha => alpha(),
        Cmd::Beta => beta(),
    }
    std::hint::black_box(&big);
}
