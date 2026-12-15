// Control flow: if/else, if let, let chains, let-else, match arms with
// guards, loops with labels, break with a value, return, `?`, `!`
// functions, code after a diverging expression.
use clap::Parser;

fn never() -> ! {
    loop {}
}

fn flow(c: bool, v: Option<u8>, r: Result<u8, E>) -> Result<u8, E> {
    let x = r?;
    if c {
        first();
    } else if let Some(y) = v && y > 1 && let Ok(z) = check(y) {
        second(z);
    } else {
        third();
    }
    let Some(w) = v else {
        return Err(E);
    };
    let n = 'outer: loop {
        for i in 0..w {
            if i == 2 {
                continue 'outer;
            }
            if i == 3 {
                break 'outer i;
            }
        }
        break 0;
    };
    let v2 = 'blk: {
        if c {
            break 'blk 1;
        }
        2
    };
    while let Some(t) = pop() {
        use_it(t);
    }
    while true {
        spin();
    }
    after_infinite();
    match cmd() {
        Cmd::Build { release } if release => build(),
        Cmd::Run(args) | Cmd::Again(args) => run(args),
        Some(..) => {}
        "literal" => {}
        other => ignore(other),
    }
    return Ok(x + n + v2);
    unreachable_call();
}

fn diverge() {
    never();
    after_never();
}
