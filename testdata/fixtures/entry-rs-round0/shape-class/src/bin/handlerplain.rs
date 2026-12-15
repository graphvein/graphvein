use clap::{Parser, Subcommand};

#[derive(Parser)]
struct Cli {
    #[arg(long)]
    name: Option<String>,
    #[command(subcommand)]
    cmd: Cmd,
}

#[derive(Subcommand)]
enum Cmd {
    Alpha,
    Beta,
}

const LIMIT: u8 = 4;

fn alpha(_name: &Option<String>, _limit: u8, _flag: bool) {
    println!("ran alpha");
}

fn beta(_limit: Option<u8>) {
    println!("ran beta");
}

fn main() {
    let cli = Cli::parse();
    match cli.cmd {
        Cmd::Alpha => alpha(&cli.name, LIMIT, true),
        Cmd::Beta => beta(Some(LIMIT)),
    }
}
