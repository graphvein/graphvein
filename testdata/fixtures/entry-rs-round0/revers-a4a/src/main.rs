use clap::Parser;

#[derive(Parser)]
#[command(name = "a4a")]
struct Cli {
    #[command(flatten)]
    globals: Globals,
    #[command(subcommand)]
    cmd: Cmd,
}

/// A Parser struct used only as a flattened part.
#[derive(Parser)]
struct Globals {
    #[arg(long)]
    verbose: bool,
}

/// A Parser enum used as a subcommand field.
#[derive(Parser)]
enum Cmd {
    Build(Box<BuildArgs>),
    Test,
}

/// A Parser struct used as a boxed variant field.
#[derive(Parser)]
struct BuildArgs {
    #[arg(long)]
    fast: bool,
}

fn build() {
    println!("ran build");
}

fn test() {
    println!("ran test");
}

fn main() {
    let cli = Cli::parse();
    let _ = cli.globals.verbose;
    match cli.cmd {
        Cmd::Build(b) => {
            let _ = b.fast;
            build()
        }
        Cmd::Test => test(),
    }
}
