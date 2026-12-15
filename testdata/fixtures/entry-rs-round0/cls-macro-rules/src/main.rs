use clap::Command;

macro_rules! sub {
    ($t:expr, $n:literal) => {
        $t.subcommand(Command::new($n))
    };
}

fn build() {
    println!("ran build");
}

fn run() {
    println!("ran run");
}

fn other() {
    println!("ran other");
}

fn main() {
    let t = sub!(sub!(Command::new("mr"), "build"), "run");
    let m = t.get_matches();
    match m.subcommand() {
        Some(("build", _)) => build(),
        Some(("run", _)) => run(),
        _ => other(),
    }
}
