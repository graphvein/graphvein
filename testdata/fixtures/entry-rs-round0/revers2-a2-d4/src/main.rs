use clap::{Parser, Subcommand};

#[derive(Parser)]
#[command(name = "d4")]
struct Cli {
    #[command(subcommand)]
    cmd: Cmd,
}

#[derive(Subcommand)]
enum Cmd {
    Build,
    Run,
}

fn pre(c: &Cmd) {
    if let Cmd::Build = c {
        other();
        std::process::exit(0);
    }
}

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
    pre(&cli.cmd);
    match cli.cmd {
        Cmd::Build => build(),
        Cmd::Run => run(),
    }
}
