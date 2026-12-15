use clap::{Parser, Subcommand};

#[derive(Parser)]
#[command(name = "s27", arg_required_else_help = true)]
struct Cli {
    #[command(subcommand)]
    cmd: Option<Cmd>,
}

#[derive(Subcommand)]
enum Cmd {
    Build,
}

fn build() {
    println!("ran build");
}

fn root() {
    println!("ran root");
}

fn main() {
    let cli = Cli::parse();
    match cli.cmd {
        Some(Cmd::Build) => build(),
        None => root(),
    }
}
