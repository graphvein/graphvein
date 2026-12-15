// Process inputs: parse_from with a literal argument list, std::env::args
// rewritten before the parse, try_get_matches_from.
use clap::{CommandFactory, Parser};

fn inputs() {
    let cli = Cli::parse_from(["tool", "--flag", "run"]);
    let mut args: Vec<String> = std::env::args().collect();
    args.insert(1, "run".to_string());
    let m = Cli::command().try_get_matches_from(args).unwrap_or_else(|e| e.exit());
    match m.subcommand() {
        Some(("run", sub)) => run(sub),
        Some((name, _)) => other(name),
        None => {}
    }
}
