// T113: refusals that stay.

pub mod helper_without_derive {
    use pm::command;

    #[derive(Clone)]
    #[command(name = "x")]
    pub struct Hc {
        pub f: &'static crate::Ra2,
    }

    pub fn d3(h: &Hc) -> u8 {
        // D: no clap derive on Hc, so `command` is pm's attribute macro
        // (it retypes f to `&Rb2`).
        h.f.m3()
    }
}

pub mod shadowed {
    use pm::Parser;

    #[derive(Parser)]
    #[command(name = "x")]
    pub struct Sp {}

    impl Sp {
        pub fn sp(&self) -> u8 {
            7
        }
    }

    pub fn d2(s: &Sp) -> u8 {
        // D: `Parser` is pm's here, an unlisted derive, so `command` is
        // no helper of a listed derive and Sp yields no typing step.
        s.sp()
    }
}
