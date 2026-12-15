use clap::{Parser, Subcommand};

macro_rules! extra {
    () => {
        #[derive(Subcommand)]
        enum Extra {
            Run,
        }
    };
}

extra!();

#[derive(Parser)]
#[command(name = "a14")]
struct Cli {
    #[command(subcommand)]
    cmd: Cmd,
}

#[derive(Subcommand)]
enum Cmd {
    #[command(flatten)]
    Extra(Extra),
    Run,
}

fn extra_run() {
    println!("ran extra_run");
}

fn run() {
    println!("ran run");
}

fn main() {
    let cli = Cli::parse();
    match cli.cmd {
        Cmd::Extra(Extra::Run) => extra_run(),
        Cmd::Run => run(),
    }
}
