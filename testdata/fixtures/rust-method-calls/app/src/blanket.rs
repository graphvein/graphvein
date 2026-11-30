use tracing::Instrument;

pub struct Job;

impl Job {
    pub fn new() -> Job {
        Job
    }

    pub fn instrument(&self) -> u32 {
        1
    }
}

pub fn run() -> u32 {
    let job = Job::new();
    // D (RM-2 refused): the file imports a non-standard external crate,
    // whose blanket trait may supply a by-value `instrument` first.
    job.instrument()
}
