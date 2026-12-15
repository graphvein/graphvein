// Cargo row DF-10: clap's derive feature is on only through the
// package's own default feature (`default = ["cli"]`, `cli =
// ["clap/derive"]`). A default build serves alpha and beta; a build with
// `--no-default-features` does not compile. The records are inferred
// under EA-7, never facts.
use clap::{Parser, Subcommand};

#[derive(Parser)]
#[command(name = "dflt")]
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
    let cli = Cli::parse();
    match cli.cmd {
        Cmd::Alpha => alpha(),
        Cmd::Beta => beta(),
    }
}
