use clap::Parser;

#[derive(Parser)]
#[command(rename_all = "snake_case", name = "tool")]
enum Cli {
    FirstOne,
    #[command(rename_all = "kebab-case")]
    SecondOne,
    #[command(name = "third")]
    ThirdOne,
}

fn first() {
    println!("ran first");
}

fn second() {
    println!("ran second");
}

fn third() {
    println!("ran third");
}

fn main() {
    let cli = Cli::parse();
    match cli {
        Cli::FirstOne => first(),
        Cli::SecondOne => second(),
        Cli::ThirdOne => third(),
    }
}
