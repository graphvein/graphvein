use clap::{Parser, Subcommand};

fn side() -> &'static str {
    std::process::exit(0)
}

#[derive(Parser)]
struct Cli {
    #[command(subcommand)]
    cmd: Cmd,
}

#[derive(Subcommand)]
enum Cmd {
    #[command(about = side())]
    Alpha,
}

fn alpha() {
    println!("ran alpha");
}

fn main() {
    let cli = Cli::parse();
    match cli.cmd {
        Cmd::Alpha => alpha(),
    }
}
