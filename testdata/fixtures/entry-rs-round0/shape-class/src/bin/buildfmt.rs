use clap::Command;

fn label() -> String {
    String::from("label")
}

fn alpha() {
    println!("ran alpha");
}

fn main() {
    let m = Command::new("buildfmt")
        .about(label())
        .subcommand(Command::new("alpha"))
        .get_matches();
    match m.subcommand() {
        Some(("alpha", _)) => alpha(),
        _ => {}
    }
}
