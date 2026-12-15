use clap::{Parser, Subcommand};

#[derive(Parser)]
#[command(name = "matching", disable_help_subcommand = true)]
struct Cli {
    #[command(subcommand)]
    cmd: Cmd,
}

#[derive(Subcommand)]
enum Cmd {
    #[command(visible_alias = "b", alias = "bld")]
    Build,
    #[command(hide = true)]
    Secret,
    #[command(external_subcommand)]
    Ext(Vec<String>),
}

fn build() {
    println!("ran build");
}

fn secret() {
    println!("ran secret");
}

fn ext() {
    println!("ran ext");
}

fn main() {
    let cli = Cli::parse();
    match cli.cmd {
        Cmd::Build => build(),
        Cmd::Secret => secret(),
        Cmd::Ext(_) => ext(),
    }
}
