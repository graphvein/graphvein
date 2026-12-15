use clap::{Parser, Subcommand};

#[derive(Parser)]
#[command(name = "dead")]
struct Cli {
    #[command(subcommand)]
    cmd: Cmd,
}

#[derive(Subcommand)]
enum Cmd {
    Build,
    Run,
}

#[allow(dead_code)]
fn never_called() -> ! {
    let _ = Cli::parse();
    unreachable!()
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
    let cli = Cli::parse();
    match cli.cmd {
        Cmd::Build => {
            std::process::exit(3);
            #[allow(unreachable_code)]
            build();
        }
        Cmd::Run => run(),
    }
}
