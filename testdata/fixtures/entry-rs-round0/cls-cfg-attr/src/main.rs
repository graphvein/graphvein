use clap::{Parser, Subcommand};

#[derive(Parser)]
#[command(name = "cfgattr")]
struct Cli {
    #[command(subcommand)]
    cmd: Cmd,
}

#[derive(Subcommand)]
enum Cmd {
    #[cfg_attr(feature = "x", command(name = "zz"))]
    Build,
    #[cfg(test)]
    Debug,
    Run,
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
    match cli.cmd {
        Cmd::Build => build(),
        Cmd::Run => run(),
        #[cfg(test)]
        Cmd::Debug => {}
    }
}
