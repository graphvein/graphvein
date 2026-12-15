use clap::{Parser, Subcommand};

macro_rules! commands {
    () => {
        #[derive(Subcommand)]
        enum Cmd {
            Build,
        }
    };
}

commands!();

#[derive(Parser)]
#[command(name = "u1")]
struct Cli {
    #[command(subcommand)]
    cmd: Option<Cmd>,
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
