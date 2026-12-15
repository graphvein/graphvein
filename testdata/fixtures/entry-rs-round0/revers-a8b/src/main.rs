use clap::Command;

fn ext(name: &str) {
    let _ = name;
    println!("ran ext");
}

fn run_extra() {
    println!("ran run_extra");
}

fn other() {
    println!("ran other");
}

fn main() {
    let m = Command::new("a8b").subcommand(Command::new("extra")).get_matches();
    match m.subcommand() {
        Some((name, _)) if name.len() > 1 => ext(name),
        Some(("extra", _)) => run_extra(),
        _ => other(),
    }
}
