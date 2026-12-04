// T113: each clap derive with its own helper attributes on the item and
// its fields.
use clap::{Args, Parser, ValueEnum};

#[derive(Parser)]
#[command(name = "x", about = "y")]
#[command(version)]
pub struct Cli {
    #[arg(long, default_value_t = 3)]
    pub n: u8,
    #[command(subcommand)]
    pub cmd: Option<Cmd>,
    #[command(flatten)]
    pub extra: Extra,
}

impl Cli {
    pub fn c1(&self) -> u8 {
        1
    }

    pub fn command(&self) -> u8 {
        2
    }
}

#[derive(clap::Subcommand)]
#[command(rename_all = "kebab-case")]
pub enum Cmd {
    Run,
}

impl Cmd {
    pub fn c3(&self) -> u8 {
        3
    }
}

#[derive(Args)]
#[group(id = "extra")]
pub struct Extra {
    #[arg(long)]
    pub e: bool,
}

impl Extra {
    pub fn c4(&self) -> u8 {
        4
    }
}

#[derive(ValueEnum, Clone)]
#[value(rename_all = "lower")]
pub enum Mode {
    Fast,
}

impl Mode {
    pub fn c5(&self) -> u8 {
        5
    }
}

#[derive(Parser)]
#[clap(name = "old")]
#[structopt(name = "older")]
pub struct Old {}

impl Old {
    pub fn c6(&self) -> u8 {
        6
    }
}

pub fn exact(cli: &Cli, cmd: &Cmd, extra: &Extra, mode: &Mode, old: &Old) -> u8 {
    // Kept (RM-1): each derive is clap's at a version read, and every
    // attribute on the item is a helper it declares.
    cli.c1() + cmd.c3() + extra.c4() + mode.c5() + old.c6()
}

pub fn trait_name_exact(cli: &Cli) -> u8 {
    // Kept (RM-1): the inherent `&self` method comes first for `&Cli`.
    cli.command()
}
