use clap::{CommandFactory, Parser, Subcommand};

#[derive(Parser)]
#[command(name = "r1")]
struct Cli {
    #[command(subcommand)]
    cmd: Cmd,
}

#[derive(Subcommand)]
enum Cmd {
    Build,
}

fn main_body() {
    println!("ran main_body");
}

fn main() {
    Cli::command().print_help().unwrap();
    main_body();
}
