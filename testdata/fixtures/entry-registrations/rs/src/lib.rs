use clap::{Args, Parser, Subcommand};

#[derive(Parser)]
pub struct Cli {
    #[command(subcommand)]
    pub action: Action,
}

#[derive(Subcommand)]
pub enum Action {
    Start,
    Stop(Stop),
    #[command(subcommand)]
    Remote(Remote),
    #[command(flatten)]
    More(More),
}

#[derive(Subcommand)]
pub enum Remote {
    Push,
    Pull,
}

#[derive(Subcommand)]
pub enum More {
    Reload,
}

#[derive(Args)]
pub struct Stop {
    pub force: bool,
}

pub mod other {
    use grammar::Parser;

    #[derive(Parser)]
    pub struct NotClap;
}

pub fn built() -> clap::Command {
    clap::Command::new("built").subcommand(clap::Command::new("one"))
}

pub fn process() -> std::process::Command {
    std::process::Command::new("ls")
}
