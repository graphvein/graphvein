use clap::{Args, Parser, Subcommand};

#[derive(Parser)]
#[command(name = "a8a")]
struct Cli {
    #[arg(long)]
    dry: bool,
    #[command(subcommand)]
    cmd: Cmd,
}

#[derive(Subcommand)]
enum Cmd {
    Build(BuildArgs),
}

#[derive(Args)]
struct BuildArgs {}

fn dry_run(_c: Cmd) {
    println!("ran dry_run");
}

fn build(_b: BuildArgs) {
    println!("ran build");
}

fn main() {
    let cli = Cli::parse();
    match cli.cmd {
        c if cli.dry => dry_run(c),
        Cmd::Build(b) => build(b),
    }
}
