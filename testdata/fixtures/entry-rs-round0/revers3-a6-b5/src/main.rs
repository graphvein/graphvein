use clap::Command;

fn poll_once<F: std::future::Future>(f: F) {
    let mut f = std::pin::pin!(f);
    let mut cx = std::task::Context::from_waker(std::task::Waker::noop());
    let _ = f.as_mut().poll(&mut cx);
}

fn build() {
    println!("ran build");
}

fn root() {
    println!("ran root");
}

fn main() {
    let mut t = Command::new("b5").subcommand_required(true).subcommand(Command::new("build"));
    poll_once(async {
        t = t.clone().subcommand(Command::new("build").alias("b"));
    });
    let m = t.get_matches();
    match m.subcommand() {
        Some(("build", _)) => build(),
        _ => root(),
    }
}
