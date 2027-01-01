const app = require("express")();
for (const n of ["testing", "e2e", "other"]) app.use("/" + n, require("./" + n));
app.listen(3000);
