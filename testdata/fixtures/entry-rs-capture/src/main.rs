// A binary root without a library path: the bin gate.
mod items;

fn main() {
    let code = run();
    std::process::exit(code);
}
