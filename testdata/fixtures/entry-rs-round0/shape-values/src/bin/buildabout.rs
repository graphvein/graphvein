use clap::Command;

fn side() -> &'static str {
    std::process::exit(0)
}

fn alpha() {
    println!("ran alpha");
}

fn main() {
    let m = Command::new("buildabout")
        .about(side())
        .subcommand(Command::new("alpha"))
        .get_matches();
    match m.subcommand() {
        Some(("alpha", _)) => alpha(),
        _ => {}
    }
}
