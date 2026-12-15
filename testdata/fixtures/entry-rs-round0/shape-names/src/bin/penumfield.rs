use clap::{Parser, Subcommand};

#[derive(Parser)]
struct Cli {
    #[command(subcommand)]
    cmd: Inner,
}

#[derive(Parser)]
#[command(name = "zzz", rename_all = "snake_case")]
enum Inner {
    FirstOne,
    #[command(subcommand)]
    Nested(Deep),
}

#[derive(Subcommand)]
enum Deep {
    DeepOne,
}

fn first() {
    println!("ran first");
}

fn deep() {
    println!("ran deep");
}

fn main() {
    let cli = Cli::parse();
    match cli.cmd {
        Inner::FirstOne => first(),
        Inner::Nested(d) => match d {
            Deep::DeepOne => deep(),
        },
    }
}
