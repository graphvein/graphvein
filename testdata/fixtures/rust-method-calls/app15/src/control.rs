// The controls: the same derives and helpers in modules without an
// attribute.
pub mod clap_mod {
    use clap::Parser;

    #[derive(Parser)]
    #[command(name = "x")]
    pub struct Cc {
        #[arg(skip)]
        pub f: crate::Ra2,
    }
}

pub mod serde_mod {
    use serde::Serialize;

    #[derive(Serialize)]
    #[serde(rename_all = "camelCase")]
    pub struct Sc {
        #[serde(skip)]
        pub f: crate::Ra2,
    }
}
