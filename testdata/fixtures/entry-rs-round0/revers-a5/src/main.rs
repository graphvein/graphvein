use clap::{Parser, Subcommand};

macro_rules! commands {
    () => {
        #[derive(Subcommand)]
        enum Gen {
            Build,
        }
    };
}

commands!();

#[derive(Parser)]
#[command(name = "a5")]
struct Cli {
    #[command(subcommand)]
    cmd: Box<Gen>,
}

fn build() {
    println!("ran build");
}

fn main() {
    let cli = Cli::parse();
    match *cli.cmd {
        Gen::Build => build(),
    }
}
