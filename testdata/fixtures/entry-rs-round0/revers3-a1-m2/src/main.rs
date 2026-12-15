use clap::{Parser, Subcommand};

#[derive(Parser, Clone)]
#[command(name = "m2")]
struct Cli {
    #[command(subcommand)]
    cmd: Cmd,
}

#[derive(Subcommand, Clone)]
enum Cmd {
    Build,
    Run,
}

fn pre(c: Cli) {
    if let Cmd::Build = c.cmd {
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
    pre(cli.clone());
    match cli.cmd {
        Cmd::Build => build(),
        Cmd::Run => run(),
    }
}
