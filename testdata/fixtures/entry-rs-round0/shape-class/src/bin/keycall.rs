use clap::{Parser, Subcommand};

fn level() -> u8 {
    2
}

#[derive(Parser)]
struct Cli {
    #[arg(long, default_value_t = level())]
    level: u8,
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

fn main() {
    let cli = Cli::parse();
    let _ = cli.level;
    match cli.cmd {
        Cmd::Alpha => alpha(),
    }
}
