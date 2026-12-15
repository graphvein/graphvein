use clap::{Parser, Subcommand};

#[derive(Parser)]
#[command(name = "d9")]
struct Cli {
    #[command(subcommand)]
    cmd: Cmd,
}

#[derive(Subcommand)]
enum Cmd {
    Build,
    Run,
}

fn build() {
    println!("ran build");
}

fn run() {
    println!("ran run");
}

fn dispatch(c: Cmd) {
    let _ = &c;
    for c in [Cmd::Run] {
        match c {
            Cmd::Build => build(),
            Cmd::Run => run(),
        }
    }
}

fn main() {
    let cli = Cli::parse();
    dispatch(cli.cmd);
}
