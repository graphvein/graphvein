use clap::{Parser, Subcommand};

#[derive(Parser)]
#[command(name = "a12")]
struct Cli {
    #[command(subcommand)]
    cmd: Cmd,
}

#[derive(Subcommand)]
enum Cmd {
    Build,
    #[cfg(feature = "x")]
    #[command(external_subcommand)]
    Ext(Vec<String>),
}

#[cfg(feature = "x")]
fn ext() {
    println!("ran ext");
}

fn build() {
    println!("ran build");
}

fn main() {
    let cli = Cli::parse();
    match cli.cmd {
        Cmd::Build => build(),
        #[cfg(feature = "x")]
        Cmd::Ext(_) => ext(),
    }
}
