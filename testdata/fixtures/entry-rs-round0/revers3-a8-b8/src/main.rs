use clap::Command;

fn build() {
    println!("ran build");
}

fn root() {
    println!("ran root");
}

fn main() {
    let mut t = Command::new("b8").subcommand(Command::new("build"));
    if std::env::args().count() > 100 {
        t = t.subcommand_required(true);
    }
    let m = t.get_matches();
    match m.subcommand() {
        Some(("build", _)) => build(),
        _ => root(),
    }
}
