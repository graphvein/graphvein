// MA-1 with an inline require of "node:path".
require("module-alias")({ base: require("node:path").resolve(__dirname) }); // MA-1; RQ-4
require("~/util"); // MA-3: app/util.js
