use clap::{Parser, Subcommand};

#[derive(Parser)]
#[command(name = "a1")]
struct Cli {
    #[command(subcommand)]
    cmd: Cmd,
}

#[derive(Subcommand)]
enum Cmd {
    #[command(rename_all = "snake_case")]
    FooBar,
    BazQux,
}

fn foo_bar() {
    println!("ran foo_bar");
}

fn baz_qux() {
    println!("ran baz_qux");
}

fn main() {
    let cli = Cli::parse();
    match cli.cmd {
        Cmd::FooBar => foo_bar(),
        Cmd::BazQux => baz_qux(),
    }
}
