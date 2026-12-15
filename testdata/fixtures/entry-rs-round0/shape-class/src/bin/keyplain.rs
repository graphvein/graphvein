use clap::{Parser, Subcommand};

const DEFAULT_LEVEL: u8 = 3;

#[derive(Parser)]
#[command(version = env!("CARGO_PKG_VERSION"), about = concat!("a ", "b"), long_about = None)]
struct Cli {
    #[arg(long, default_value_t = DEFAULT_LEVEL)]
    level: u8,
    #[arg(long, value_parser = clap::value_parser!(u8).range(1..))]
    count: Option<u8>,
    #[command(subcommand)]
    cmd: Cmd,
}

#[derive(Subcommand)]
enum Cmd {
    /// The first.
    #[command(alias = "a")]
    Alpha {
        #[arg(short, default_value_t = -1)]
        n: i32,
    },
}

fn alpha() {
    println!("ran alpha");
}

fn main() {
    let cli = Cli::parse();
    let _ = (cli.level, cli.count);
    match cli.cmd {
        Cmd::Alpha { .. } => alpha(),
    }
}
