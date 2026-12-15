use clap::{Parser, Subcommand};

#[derive(Parser)]
#[command(name = "m1")]
struct Cli {
    #[command(subcommand)]
    cmd: Cmd,
}

#[derive(Subcommand)]
enum Cmd {
    Build,
    Run,
}

impl Cli {
    fn pre(&self) {
        if let Cmd::Build = self.cmd {
            other();
            std::process::exit(0);
        }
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
    cli.pre();
    match cli.cmd {
        Cmd::Build => build(),
        Cmd::Run => run(),
    }
}
