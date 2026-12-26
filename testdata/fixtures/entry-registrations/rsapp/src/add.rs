#[derive(clap::Parser)]
pub struct Opts {
    name: String,
}

pub fn run(opts: Opts) {
    println!("{}", opts.name);
}
