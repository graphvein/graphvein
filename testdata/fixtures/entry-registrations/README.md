# Commands and tools found, not read (row EF-19)

Files that register commands or tools with a library Graphvein reads.
`py/shop/cli.py`: a group with a class of its own refuses the program: one
notice with the count. `py/shop/tools.py` registers tools on the server
`py/shop/server.py` makes, which no program runs: a notice.
`py/shop/plain.py` is a program whose commands are read, one through
`add_command`: no notice. `py/shop/other.py` calls `.command` and `.tool` on
its own objects: no notice. `py/shop/injected.py` takes the server as an
annotated parameter: a notice. `ts/src/commands.ts` adds commands to a
commander program it gets as a parameter, `ts/src/other.ts` calls `.command`
on an object that is not commander's. `go/cmd/tool/main.go` has a command
whose name is not a literal; `rs/src/lib.rs` derives a clap parser no program
uses.

Commands that are read give no notice: `ts/bin/shop.js` passes made commands
to `.addCommand`, and `rsapp` holds a variant's struct in another file. In
`rs/src/lib.rs` each variant counts, and `Command::new` of clap, not the one of
the standard library. `ts/src/typed.ts` counts a parameter whose stated type
comes from the library, not one of a type of its own. `ts/src/required.cjs`
takes commander by `require`; `py/shop/web.py` registers Flask commands. Three
files get a notice without a number: `ts/src/folder.cjs` (yargs' `commandDir`),
`ts/src/handler.ts` and `py/shop/lowlevel.py` (a hand-written tools list).
