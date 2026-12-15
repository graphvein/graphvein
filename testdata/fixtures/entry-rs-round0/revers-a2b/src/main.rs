use clap::{Parser, Subcommand, Args};

#[derive(Parser)]
#[command(name = "a2b")]
struct Cli {
    #[command(subcommand)]
    cmd: Cmd,
}

#[derive(Subcommand)]
enum Cmd {
    Run(RunArgs),
}

#[derive(Args)]
#[command(subcommand_required = true)]
struct RunArgs {
    #[command(subcommand)]
    inner: Option<Inner>,
}

#[derive(Subcommand)]
#[command(subcommand_required = false)]
enum Inner {
    Fast,
}

fn run() {
    println!("ran run");
}

fn fast() {
    println!("ran fast");
}

fn main() {
    let cli = Cli::parse();
    match cli.cmd {
        Cmd::Run(a) => match a.inner {
            Some(Inner::Fast) => fast(),
            None => run(),
        },
    }
}
