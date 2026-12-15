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

struct Guard;

impl Drop for Guard {
    fn drop(&mut self) {
        std::process::exit(0);
    }
}

fn main() {
    let _ = Guard;
    let cli = Cli::parse();
    match cli.cmd {
        Cmd::Alpha => alpha(),
        Cmd::Beta => beta(),
    }
}
