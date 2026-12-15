use clap::{Args, Parser, Subcommand};

/// A derive tree: nested subcommands, aliases, a hidden command, a
/// handler reached through a hand-over and through the arm binding.
#[derive(Parser)]
#[command(name = "tool", version, about)]
struct Cli {
    #[command(subcommand)]
    command: Commands,
}

#[derive(Subcommand)]
enum Commands {
    /// Build the project.
    #[command(alias = "b")]
    Build,
    #[command(hide = true)]
    Clean,
    Remote(RemoteArgs),
}

#[derive(Args)]
struct RemoteArgs {
    #[command(subcommand)]
    action: RemoteAction,
}

#[derive(Subcommand)]
enum RemoteAction {
    Add { name: String },
    List,
}

fn build() {}

fn clean() {}

fn remote_add(_name: String) {}

fn remote_list() {}

fn run(cli: Cli) {
    match cli.command {
        Commands::Build => build(),
        Commands::Clean => clean(),
        Commands::Remote(args) => match args.action {
            RemoteAction::Add { name } => remote_add(name),
            RemoteAction::List => remote_list(),
        },
    }
}

fn main() {
    let cli = Cli::parse();
    run(cli);
}
