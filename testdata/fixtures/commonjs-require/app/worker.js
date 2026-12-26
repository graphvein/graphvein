// A registration whose base the syntax does not fix (the working
// directory): this file's table is unknown, so its aliased specifiers are
// refused; the other registrations of the package still apply elsewhere.
require("module-alias")({ base: process.cwd() }); // RQ-4 (declared package)
require("~/util"); // alias_unread
