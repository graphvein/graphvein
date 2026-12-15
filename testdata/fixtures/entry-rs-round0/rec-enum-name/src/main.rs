use clap::Parser;

#[derive(Parser)]
#[command(name = "tool")]
enum Cmd {
    Build,
    Run,
}

fn build() {
    println!("ran build");
}

fn run() {
    println!("ran run");
}

fn main() {
    match Cmd::parse() {
        Cmd::Build => build(),
        Cmd::Run => run(),
    }
}
