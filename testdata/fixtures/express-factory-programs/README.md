# Programs with router and app factories

Rows EF-1 to EF-5 and EX-R1 of docs/extract/routes.md
(`TestExpressFactoryPrograms`). Each folder is a small Express program, written by
hand; nothing needs installing. `answers.json` lists the fixed GET paths that
each one answers when Express 4.21.1 or 5.1.0 runs it (both answer the same):
every text of a program, and every two or three of them joined, was requested.

A path that a route names and Express does not answer is an error unless the test
says why. What Express answers and no route names is in
`../express-factory-programs.golden.json`: these forms are not read (a class, a
loop, a list of mounts, a member that the factory replaces).
