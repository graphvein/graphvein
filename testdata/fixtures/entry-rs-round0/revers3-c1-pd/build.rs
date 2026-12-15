// A build script with a parse and a dispatch; cargo runs it before the build
// with no command-line arguments, so it is no program of the package.
use clap::{Parser, Subcommand};

#[derive(Parser)]
struct BuildCli {
    #[command(subcommand)]
    cmd: Option<BuildCmd>,
}

#[derive(Subcommand)]
enum BuildCmd {
    Gen,
}

fn main() {
    if let Ok(cli) = BuildCli::try_parse() {
        match cli.cmd {
            Some(BuildCmd::Gen) => println!("cargo:warning=gen"),
            None => {}
        }
    }
}
