use clap::{Arg, ArgAction, Command};

fn alpha() {
    println!("ran alpha");
}

fn beta() {
    println!("ran beta");
}

fn main() {
    let m = Command::new("buildargs")
        .about(concat!("builds ", "args"))
        .arg(Arg::new("verbose").long("verbose").action(ArgAction::SetTrue))
        .subcommand(Command::new("alpha").arg(Arg::new("name").long("name").default_value("x")))
        .subcommand(Command::new("beta").about("b"))
        .get_matches();
    match m.subcommand() {
        Some(("alpha", _)) => alpha(),
        Some(("beta", _)) => beta(),
        _ => {}
    }
}
