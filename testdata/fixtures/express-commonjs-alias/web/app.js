const path = require("path");
// The module-alias registration (row MA-1 of the TypeScript structure
// contract): `~` is this directory.
require("module-alias")({ base: path.resolve(__dirname) });
const express = require("express");

const app = express();

// A1: a router required through the alias.
app.use("/a1", require("~/routes/a1"));

// A2: a member of an aliased module's exports object, destructured.
const { avatar } = require("~/routes/a2");
app.use("/a2", avatar);

// M1: `module.exports = router` with a member written onto the router.
app.use("/m1", require("./routes/m1"));

// M2: the member written is a router method (`use`).
app.use("/m2", require("./routes/m2"));

// M3: the member is written before `module.exports = router`.
app.use("/m3", require("./routes/m3"));

// M4: `exports.helper` after `module.exports = router` writes the old
// exports object.
app.use("/m4", require("./routes/m4"));

module.exports = app;
