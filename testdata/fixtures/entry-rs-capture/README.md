Golden capture fixtures of the Rust entry point payload (T104 unit RB1,
`internal/lang/rust` TestEntryCaptureRS): one file per group of read kinds
and per class of the Rust audits' common context (items, control flow,
lazily evaluated operands, exits, shadowing, startup checks, macros,
identifiers, process inputs), the gates (library, a `main.rs` and a
`bin/` file, a module-level `fn main`), a lite record, a file without
anything to keep, the refused kinds and a parse error. The files are
capture inputs only: they are not compiled and need not type-check.
Each `<file>.golden.json` is the file's `RsEntry` payload.
