# Express CommonJS fixture: module-alias and mixed exports

Hand-written Express code in CommonJS; nothing is installed or executed by
the tests. No inert-name mapping is needed. `web/app.js` exports the app so
an oracle can serve it (with Express and module-alias installed beside a
copy of the fixture).

`docs/extract/routes.md`, Express "CommonJS modules":

- A1 (row CJ-U5) `app.use("/a1", require("~/routes/a1"))`, the `~` alias of
  `web/package.json` registered at the top of `web/app.js`: `/a1/x`.
- A2 (row CJ-U5) `const { avatar } = require("~/routes/a2")`, a member of
  the exports object (CJ-E2): `/a2/upload`.
- M1 (row CJ-E5) `module.exports = router` followed by
  `module.exports.handleUpload = handleUpload`: the router is the module's
  value: `/m1/y`.
- M2 (row CJ-E5, refused) the member written is `use`, a router method: no
  value, `/m2/z` keeps no path (recall left: Express still serves it, the
  method is replaced after the registration).
- M3 (row CJ-E4) the member is written before `module.exports = router`:
  no value, `/m3/w` keeps no path (recall left).
- M4 (row CJ-E4) `exports.helper` after `module.exports = router` writes
  the replaced exports object: no value, `/m4/v` keeps no path (recall
  left).
