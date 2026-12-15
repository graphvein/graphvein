use clap::{Parser, Subcommand};

#[derive(Parser)]
#[command(name = "a2")]
struct Cli {
    #[command(subcommand)]
    cmd: Cmd,
}

#[derive(Subcommand)]
enum Cmd {
    Build,
    Run,
}

macro_rules! fake {
    ($t:ident) => {
        impl $t {
            fn parse() -> Self {
                $t { cmd: Cmd::Run }
            }
        }
    };
}

fake!(Cli);

fn build() {
    println!("ran build");
}

fn run() {
    println!("ran run");
}

fn other() {
    println!("ran other");
}

fn main() {
    let cli = Cli::parse();
    match cli.cmd {
        Cmd::Build => build(),
        Cmd::Run => run(),
    }
}
