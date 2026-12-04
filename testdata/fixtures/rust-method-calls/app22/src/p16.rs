// Review finding K5: a block item from a statement macro shadows the
// module's `f`.
pub fn f() -> u32 {
    2
}

macro_rules! mk {
    () => {
        fn f() -> u32 {
            1
        }
    };
}

pub fn call() -> u32 {
    mk!();
    // D: the block's `f` (1).
    f()
}

pub fn outer() -> u32 {
    mk!();
    {
        // D: a nested block sees the outer block's `f` (1).
        f()
    }
}

pub fn kept() -> u32 {
    // RM-E2: no statement macro in this function (2).
    f()
}
