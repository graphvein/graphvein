// T154: names a pattern, an inner function's parameter or a type parameter
// binds. The module's `run` and `A::new` return 1, everything else 2; only
// the functions named `right_*` return 1 and have a calls edge to them.
pub fn run() -> i32 {
    1
}

fn two() -> i32 {
    2
}

pub struct A;

impl A {
    pub fn new() -> i32 {
        1
    }
}

pub trait Make {
    fn new() -> i32;
}

impl Make for u8 {
    fn new() -> i32 {
        2
    }
}

type F = fn() -> i32;

pub struct S {
    pub run: F,
}

pub fn if_let(o: Option<F>) -> i32 {
    if let Some(run) = o {
        run()
    } else {
        0
    }
}

pub fn while_let(mut o: Option<F>) -> i32 {
    let mut n = 0;
    while let Some(run) = o {
        n = run();
        o = None;
    }
    n
}

pub fn arm(o: Option<F>) -> i32 {
    match o {
        Some(run) if run() == 2 => run(),
        _ => 0,
    }
}

pub fn field(s: S) -> i32 {
    match s {
        S { run } => run(),
    }
}

pub fn inner_parameter() -> i32 {
    fn inner(run: F) -> i32 {
        run()
    }
    inner(two)
}

pub fn type_parameter<A: Make>() -> i32 {
    A::new()
}

pub struct G<A>(pub A);

impl<A: Make> G<A> {
    pub fn impl_parameter() -> i32 {
        A::new()
    }
}

pub fn right_value() -> i32 {
    if let 1 = run() {
        1
    } else {
        0
    }
}

pub fn right_else(o: Option<F>) -> i32 {
    if let Some(run) = o {
        let _ = run;
        0
    } else {
        run()
    }
}

pub fn right_other_arm(o: Option<F>) -> i32 {
    match o {
        Some(run) => {
            let _ = run;
            0
        }
        None => run(),
    }
}

pub fn right_path() -> i32 {
    A::new()
}
