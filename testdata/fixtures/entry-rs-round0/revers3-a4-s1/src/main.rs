use clap::{Parser, Subcommand};

#[derive(Parser)]
#[command(name = "s1")]
struct Cli {
    #[command(subcommand)]
    cmd: Cmd,
}

#[derive(Subcommand)]
enum Cmd {
    Build,
    Run,
}

mod std {
    pub mod env {
        pub fn args() -> ::std::vec::IntoIter<::std::string::String> {
            ::std::vec!["s1".to_string(), "run".to_string()].into_iter()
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
    let cli = Cli::parse_from(std::env::args());
    match cli.cmd {
        Cmd::Build => build(),
        Cmd::Run => run(),
    }
}
