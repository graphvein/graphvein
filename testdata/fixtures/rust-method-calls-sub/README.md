# rust-method-calls-sub

T109 Revision 5: a package indexed alone, with no workspace manifest in
view. `TestRustMethodCallSubFixture` indexes a copy without `.git` or with a
`.git` file (a submodule; T109 Revision 6) (the
call claims nothing: a workspace above the indexed folder may own the
package) and with an empty `.git` directory added (a repository root: the
package's own lockfile is used and the call is claimed).
