# ADR 0151 - Routes, links and tables that small causes hide or get wrong

**Status:** Accepted (delegated review, 2027-01-01)
**Date:** 2026-12-31

## Context

Four measured projects and the Sock Shop repositories showed two kinds of
faults: links that rest on equal paths alone, and routes, addresses and tables
that disappear because one small form is not read.

## Descriptions and the server they belong to

A service and the gateway in front of it have the same methods and paths. In a
project of the Sock Shop repositories the descriptions of `user` and
`catalogue`, whose routes are not read, were linked to 13 routes of
`front-end`. Kept in one repository, the same code gave 15 such links.

Options:

1. Refuse only when the description's repository looks like a server. "Looks
   like" has no closed list, and the next service without a sign is linked wrong.
2. Compare the host of `servers` with the names of services. Many descriptions
   name none, or a public host.
3. Ask for evidence (chosen). Across repositories a description links only when
   calls generated from it are linked to one other repository (row PL-L5), or a
   `consumes` entry names it (PL-L6); anything else is row PL-R17. Inside one
   repository a description in the folder of one server documents that server
   only (row OA-R2), the packages of the repository that its manifest names
   included; a copy in a web app or in `docs/` is linked as before.

Consequence: a client repository whose calls are written by hand, or generated
by another tool than Orval, needs a `consumes` entry for its description. Its
calls are linked as before. The route page, the project page and the API say which
descriptions have no known server and why, and `graphvein project suggest` asks
"Does front-end serve this API?" when exactly one other member has a route for
every operation that matches any (row SG-M6). It is a question, because a gateway
has these paths too: accepting it is left to the person.

## A Next.js configuration that is not read

`withSentryConfig(config, options)` made all 237 routes of one project
disappear, because the configuration might set `pageExtensions`.

Options:

1. Keep it so, and say it. The page then lacks the whole API for a key that
   almost no project sets.
2. Read every plugin call as "the first argument is the configuration". Wrong for
   `plugin(options, config)`, and then the base path is wrong.
3. Follow names and calls in turn, and take the first of several arguments only
   when the call shows that it is the configuration; where the configuration
   stays unread, keep the default extensions as a named assumption (chosen, rows
   NX-P2 and NX-V4). A file that names `pageExtensions` without a list of texts
   still gives no routes. The base path stays unknown, so no full path is shown.

A key counts as absent only when the file names it nowhere outside the object the
configuration leads to. Following every way in which a program may write it (a
plugin of its own, another name, a merge) would always miss one; the name in the
file is the common sign of all of them. A path with an unknown base path names
the assumption like any other path, once where all routes of a list share it.

## Apps and routers that the project's own functions make

One project makes every app and router with two functions of its own, and 416 of
its 417 routes were hidden. Three limits stood in a row: a function written
straight into `module.exports` was no function, a factory that calls a factory
was refused, and a factory with two calls shared one object, so what was
registered on it outside its body had no path.

Options for the third limit:

1. Give the shared object the paths of all calls. Then a route of one call gets
   the paths of the others, which is wrong.
2. One object for each call, which holds what the body registers (chosen, row
   EF-5). The body's routes get the paths of every call, a route added to one
   call's object only its own.

Middleware of the body runs before a route that is added later, but the two stand
in different functions, so the order is not proven: such a route is "not
known", never "none seen". A mount in a form that is not read still gives no path
(row EX-R1). What the body does with its object it does with the object of each
call: an app that the body mounts has no root of its own. A body that replaces a
member which Express reads or calls (`r.get = ...`) is no factory, because the
paths of its routes are no longer the written ones. The calls of a test give the program's routes no path of their own.

`require("express")()` was skipped because the inner and the outer call start at
the same place; the key of a visited expression now has its length too.

## Addresses in an object of settings

`env.API_URL` with `env` made by `createEnv`, and `window.config.apiUrl`, dropped
the written path behind them. The member is read as what stands behind it (rows
ES-1 to ES-3): an environment variable where the call's options show it, else a
setting whose value is not known. Both use the existing rows for such a base, so
a link still names the assumption that the setting holds no path, at 0.3 for
`window`. A schema that changes the value is not read.

## A route that stands in the same list as its "unmatched" call

In three measured projects most calls with the status "unmatched" had their route
in the list beside them: the start of one of the two paths was not read.

Options:

1. Link such a call when only one route fits. Equal ends of two paths prove
   nothing about their starts: this is the kind of link that was wrong elsewhere.
2. Keep "no route matches". It is false, and it hides the way to the answer.
3. Say what is known (chosen, rows PR-1 and PR-2): the call stays without a link,
   its reason names the route that fits and the start that is not read, and it
   stands in a group of its own, "Possible route, not linked". The index keeps the
   status `unmatched`, so what reads it stays right; one function
   (`clients.GroupStatus`) gives the group to every view, answer and file.

One start is known better than the others. The `basePath` of a Next.js application
is empty or a path, and nothing else. When it is one environment variable, a call
of the same application whose whole address is a route's template is linked, with
the empty value as a named assumption, at 0.3 (row NX-L4). A path that a committed
file or the code gives the variable counts in its place.

## Which server a catch-all belongs to

A route without a literal segment (`/`, `/{id}`, `/{*}`) takes every address. Row
LF-4 asked whether the caller talks to the *program* that holds it. In one project a
program serves a page for a login and a local copy of the API beside each other, and
56 of 68 links led to one of their catch-alls, 0.9 and without an assumption.

Options:

1. Never link to such a route. Safe, and a page served by one small server loses its
   only link.
2. Compare the number of routes of each server. It says nothing about the caller.
3. Ask for evidence of the *server*, the router at the root of the route's path, and
   link only when no code that is not read may answer first (chosen). A call then
   rests on the named assumption LF-V1 at 0.3, or stands under "Possible route, not
   linked" with the code that is not read.

Measured on 36 recall repositories, 27 corpora, Ghost, Gitea, langfuse, T3 Code and
AutoGPT: only the project above had such links. All 56 were wrong and are gone; its
12 right links stay. So no link of this kind has been judged right yet, and 0.3 stands.

Two kinds of servers take no call of the program at all: one that a test file makes
for itself answers that test and its package only (row LF-7), and a router served on
a local socket answers no HTTP address (row LF-8).

## The Prisma client of another package

Several apps of a repository often use one database package. Only the package with
the schema was read, so 1,293 calls of two apps reached no table and nothing said
so.

Options:

1. Use the repository's one schema for every package. In a package with a tRPC
   caller, `caller.project.create()` would then write a table.
2. Take each value of a file that makes a client. Such files also export
   `createCaller({ prisma })` and `new Service(prisma)`, whose methods can have the
   same names.
3. Follow the client to its construction (chosen, row CT-R4): a closed list of what
   an exported value may be, also through other files of its package. An imported
   client, also inside its `$transaction`, then rests on what CT-R1 rests on in the
   owner's package. The missing schema of an importing package stays a note when
   the package calls a model on another imported value.
4. Take a client that is handed on (`ctx.prisma`, `tx`) as the one its package
   imports, under the new assumption TA-V6 at 0.6 (chosen beside 3): 73 of 74
   judged places were right, but they come from three repositories. A package that
   imports the clients of two schemas gets no such link, nor does a variable that
   the file declares and fills itself.
