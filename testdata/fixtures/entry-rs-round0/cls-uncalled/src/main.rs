use clap::Command;

trait Register {
    fn register(self) -> Self;
}

impl Register for Command {
    fn register(self) -> Self {
        self.subcommand(Command::new("ghost"))
    }
}

#[allow(dead_code)]
fn unused_tree() -> Command {
    Command::new("unused").subcommand(Command::new("other"))
}

fn build() {
    println!("ran build");
}

fn other() {
    println!("ran other");
}

fn main() {
    let t = Command::new("uncalled").subcommand(Command::new("build"));
    let m = t.get_matches();
    match m.subcommand() {
        Some(("build", _)) => build(),
        _ => other(),
    }
}
