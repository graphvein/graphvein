use clap::Command;

fn build() {
    println!("ran build");
}

fn other() {
    println!("ran other");
}

fn main() {
    let mut t = Command::new("lazy").subcommand(Command::new("build"));
    // `&&` does not evaluate its right operand when the left is false.
    let _ = std::env::args().len() > 1000 && {
        t = t.clone().subcommand(Command::new("ghost"));
        true
    };
    // A closure that is never called.
    let _never = || Command::new("x").subcommand(Command::new("never"));
    // `any` stops at the first match: only the first element registers.
    let words = ["first", "second"];
    let _ = words.iter().any(|w| {
        t = t.clone().subcommand(Command::new(*w));
        true
    });
    // `?` in a closure returns early before the registration.
    let r: Option<()> = (|| {
        let v: Option<u8> = None;
        v?;
        t = t.clone().subcommand(Command::new("after"));
        Some(())
    })();
    let _ = r;
    let m = t.get_matches();
    match m.subcommand() {
        Some(("build", _)) => build(),
        _ => other(),
    }
}
