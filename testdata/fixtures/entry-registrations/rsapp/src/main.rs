use clap::Parser;

mod add;

#[derive(Parser)]
struct Cli {
    #[command(subcommand)]
    action: Action,
}

#[derive(clap::Subcommand)]
enum Action {
    Add(add::Opts),
}

fn main() {
    let cli = Cli::parse();
    match cli.action {
        Action::Add(opts) => add::run(opts),
    }
}
