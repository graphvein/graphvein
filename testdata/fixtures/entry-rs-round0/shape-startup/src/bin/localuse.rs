use clap::{Parser, Subcommand};

mod one {
    use super::*;
    #[derive(Parser)]
    pub struct Cli {
        #[command(subcommand)]
        pub cmd: Cmd,
    }
    #[derive(Subcommand)]
    pub enum Cmd {
        Alpha,
        Beta,
    }
}

mod two {
    use super::*;
    #[derive(Parser)]
    pub struct Cli {
        #[command(subcommand)]
        pub cmd: Cmd,
    }
    #[derive(Subcommand)]
    pub enum Cmd {
        Gamma,
        Delta,
    }
}

use one::Cli;

fn gamma() {
    println!("ran gamma");
}

fn delta() {
    println!("ran delta");
}

fn main() {
    use two::Cli;
    let cli = Cli::parse();
    match cli.cmd {
        two::Cmd::Gamma => gamma(),
        two::Cmd::Delta => delta(),
    }
}

#[allow(dead_code)]
fn other() {
    let _ = Cli::command_for_unused();
}

impl Cli {
    #[allow(dead_code)]
    fn command_for_unused() {}
}
