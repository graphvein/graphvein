use clap::Subcommand;

#[derive(clap::Parser)]
#[command(name = "a3")]
struct Cli {
    #[command(subcommand)]
    cmd: Cmd,
}

#[derive(Subcommand)]
enum Cmd {
    Build,
    Run,
}

trait Fake: Sized {
    fn make() -> Self;
    fn parse() -> Self {
        Self::make()
    }
}

impl Fake for Cli {
    fn make() -> Self {
        Cli { cmd: Cmd::Run }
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
    match cli.cmd {
        Cmd::Build => build(),
        Cmd::Run => run(),
    }
}
