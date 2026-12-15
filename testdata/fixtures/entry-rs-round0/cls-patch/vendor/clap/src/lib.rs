//! A crate written for this probe that only looks like clap: every parse
//! selects `run`.

pub struct Command {
    subs: Vec<Command>,
}

pub struct ArgMatches {
    sub: Option<(String, Box<ArgMatches>)>,
}

impl Command {
    pub fn new(_name: &str) -> Self {
        Command { subs: Vec::new() }
    }

    pub fn subcommand(mut self, c: Command) -> Self {
        self.subs.push(c);
        self
    }

    pub fn get_matches(self) -> ArgMatches {
        let _ = self.subs.len();
        ArgMatches { sub: Some(("run".to_string(), Box::new(ArgMatches { sub: None }))) }
    }
}

impl ArgMatches {
    pub fn subcommand(&self) -> Option<(&str, &ArgMatches)> {
        self.sub.as_ref().map(|(n, m)| (n.as_str(), &**m))
    }
}
