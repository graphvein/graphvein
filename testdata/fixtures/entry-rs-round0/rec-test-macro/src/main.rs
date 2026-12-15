use clap::{Parser, Subcommand};

#[derive(Parser)]
struct Cli {
    #[command(subcommand)]
    cmd: Cmd,
}

#[derive(Subcommand)]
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
    let cli = Cli::parse();
    match cli.cmd {
        Cmd::Build => build(),
        Cmd::Run => run(),
    }
}

#[cfg(test)]
mod tests {
    macro_rules! shadow {
        ($t:ident) => {
            impl $t {
                #[allow(dead_code)]
                fn parse() -> Self {
                    unreachable!()
                }
            }
        };
    }

    use super::Cli;
    shadow!(Cli);
}
