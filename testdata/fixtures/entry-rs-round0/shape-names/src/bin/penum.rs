use clap::Parser;

#[allow(non_camel_case_types)]
#[derive(Parser)]
enum Cli {
    HTTPServer,
    V2Beta,
    HTTP2Server,
    ABC1Def,
    FooBAR,
    A1B2,
    r#Type,
    Foo_bar,
    #[command(rename_all = "camelCase")]
    CamelThisXML,
    #[command(rename_all = "PascalCase")]
    pascal_this_one,
    #[command(rename_all = "lower")]
    LowerThisOne,
    #[command(rename_all = "UPPER")]
    UpperThisOne,
    #[command(rename_all = "verbatim")]
    VerbatimThis_One,
    #[command(rename_all = "SCREAMING_SNAKE_CASE")]
    ScreamThisOne,
    #[command(rename_all = "Kebab Case")]
    SpacedStyleName,
}

fn h(n: &str) {
    println!("ran {n}");
}

fn main() {
    let cli = Cli::parse();
    match cli {
        Cli::HTTPServer => h("a"),
        Cli::V2Beta => h("b"),
        Cli::HTTP2Server => h("c"),
        Cli::ABC1Def => h("d"),
        Cli::FooBAR => h("e"),
        Cli::A1B2 => h("f"),
        Cli::r#Type => h("g"),
        Cli::Foo_bar => h("h"),
        Cli::CamelThisXML => h("i"),
        Cli::pascal_this_one => h("j"),
        Cli::LowerThisOne => h("k"),
        Cli::UpperThisOne => h("l"),
        Cli::VerbatimThis_One => h("m"),
        Cli::ScreamThisOne => h("n"),
        Cli::SpacedStyleName => h("o"),
    }
}
