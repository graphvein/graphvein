// Review finding J5 in a module other than the root, and an alias in a
// module (it binds the name there).
pub fn call() -> u32 {
    // D: the root's configured alias (j5b's 2; with `nope` 1).
    j5b::f()
}

pub mod inner {
    extern crate j5a as j5c;

    pub fn call() -> u32 {
        // D: the module's alias binds `j5c` (j5a's 1).
        j5c::f()
    }
}
