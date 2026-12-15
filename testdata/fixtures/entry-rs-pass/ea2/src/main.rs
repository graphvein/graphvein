use clap::{Parser, Subcommand};

/// clap 4.6.10 is locked: newer than the newest admitted 4.6 release, so
/// the records rest on EA-2; the startup call before the parse adds EA-3
/// and EA-5.
#[derive(Parser)]
struct Cli {
    #[command(subcommand)]
    command: Commands,
}

#[derive(Subcommand)]
enum Commands {
    Serve,
}

fn setup() {}

fn serve() {}

fn main() {
    setup();
    let cli = Cli::parse();
    match cli.command {
        Commands::Serve => serve(),
    }
}
