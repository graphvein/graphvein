use clap::Command;

/// A builder tree from a function, dispatched on `subcommand()`.
fn cli() -> Command {
    Command::new("bld")
        .subcommand(Command::new("init").visible_alias("i"))
        .subcommand(Command::new("check").subcommand_required(true).subcommand(Command::new("all")))
}

fn init() {}

fn check_all() {}

fn main() {
    let matches = cli().get_matches();
    match matches.subcommand() {
        Some(("init", _)) => init(),
        Some(("check", sub)) => match sub.subcommand() {
            Some(("all", _)) => check_all(),
            _ => {}
        },
        Some(("i", _)) => init(),
        _ => {}
    }
}
