use clap::Command;

macro_rules! required {
    ($c:ident) => {
        $c = $c.subcommand_required(true);
    };
}

fn build() {
    println!("ran build");
}

fn root() {
    println!("ran root");
}

fn main() {
    let mut t = Command::new("b7").subcommand(Command::new("build"));
    required!(t);
    let m = t.get_matches();
    match m.subcommand() {
        Some(("build", _)) => build(),
        _ => root(),
    }
}
