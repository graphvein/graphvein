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
    let mut t = Command::new("b7").subcommand(Command::new("build"));
    let mut set = async || {
        t = t.clone().subcommand_required(true);
    };
    poll_once(set());
    let m = t.get_matches();
    match m.subcommand() {
        Some(("build", _)) => build(),
        _ => root(),
    }
}
