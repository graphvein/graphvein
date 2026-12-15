#[path = "src/cli.rs"]
mod cli;

fn main() {
    let _ = <cli::Cli as clap::CommandFactory>::command();
}
