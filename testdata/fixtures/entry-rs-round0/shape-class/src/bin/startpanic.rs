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

#[allow(unreachable_code)]
fn main() {
    todo!();
    let cli = Cli::parse();
    match cli.cmd {
        Cmd::Alpha => alpha(),
    }
}
