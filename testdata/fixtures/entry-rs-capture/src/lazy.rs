// Lazily evaluated operands and work that may never run: && and ||,
// decided literals, closures never called, async blocks never polled,
// short-circuiting iterator methods, lazy statics, debug_assert.
use clap::Command;
use std::sync::LazyLock;

static CMD: LazyLock<Command> = LazyLock::new(|| Command::new("lazy"));

fn lazy(a: bool, items: Vec<u8>) {
    let _ = a && register();
    let _ = a || register();
    let _ = false && never_runs();
    let _ = true || never_runs();
    if false {
        dead();
    } else {
        live();
    }
    while false {
        dead_loop();
    }
    let unused = || register();
    let called = || register();
    called();
    (|| inline())();
    async { never_polled().await };
    let fut = async move { polled().await };
    block_on(fut);
    items.iter().any(|x| check(*x));
    items.iter().map(|x| transform(*x));
    let opt = Some(1).map(|v| v + 1).unwrap_or_else(|| fallback());
    debug_assert!(expensive());
    std::thread::spawn(move || background());
}
