// Specifier outcomes of rows RQ-2..RQ-4 and the default branch.
require("./data.json"); // RQ-2: app/data.json
require("./dir/"); // RQ-2: app/dir/index.js (trailing slash: directory only)
require("./withmain"); // RQ-2: app/withmain/lib/entry.js ("main" + .js)
require("./badmain"); // RQ-2: app/badmain/index.js (a "main" naming nothing)
require("./missing"); // RQ-2 refusal: unresolved_import warning
require("./lib/vendor"); // require_unscanned: lib/vendor (never scanned) comes first
require("#internal"); // require_unmodelled
require("pkg-a"); // RQ-3: packages/pkg-a/cjs.js (exports, require condition)
require("pkg-a/sub/x"); // RQ-3: packages/pkg-a/lib/x.js (pattern)
require("pkg-a/internal/y"); // workspace_entry_missing (null target)
require("pkg-b"); // RQ-3: packages/pkg-b/lib/main.js
require("pkg-dist"); // workspace_entry_missing (main is build output)
require("fs"); // RQ-4
require("node:path"); // RQ-4
require("lodash").map([], String); // RQ-4 (declared at the root)
require("leftpad"); // undeclared_package
require("~nope"); // not_a_package (no alias: "~nope" is not "~" or "~/...")
