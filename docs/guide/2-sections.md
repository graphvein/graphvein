# The sections

Each part of Graphvein answers one kind of question. Every view links down
to the exact line, which opens in your editor.

## Overview: the repository at a glance

What is this repository? The [Overview](#/overview) opens first. It lists
the parts by the layers of the map, its main links, the routes and client calls with how many are linked, the database tables
Graphvein reads, and what it could not read. A count it does not have is
left out, never shown as zero. The label-style question is asked here once.

The second tab, "Written by your agent", shows an overview in words. Copy the
instruction there into your own coding agent: it gets the main facts from
Graphvein, writes the page and names the code behind every statement. The number
after a statement opens that code. Graphvein checks that the code exists, not
that the sentences are right, and marks a statement when its code changes.
Graphvein itself calls no model ([graphvein task](../cli/task.md)).

## API: routes and their callers

Which calls reach this route? [API](#/api) lists every route Graphvein found
(HTTP routes, Tauri commands, Electron channels and Next.js server actions) and, for the one you
pick, the calls matched to it. The cards above the list count the calls that
are linked, unmatched, dynamic or behind a wrapper; select a count to see the
calls behind it. The Flow tab draws a route's callers, its handler and the
tables it reads and writes. In a project, calls from the other repositories
are listed too. A route without a linked caller names the calls that may
still reach it and the client code Graphvein does not read.

## Login checks: which routes ask for a login

Which routes refuse a request without a login? In [API](#/api) each HTTP route
has an icon for its login check: seen, none seen or not known. "Login check"
above the list shows only the routes of one state. The Overview tab of a route names the check with its file and line, or the reason why none
was seen or why it is not known.

A check may ask another service, and a service may have no check because only
another one calls it. The route's page then says which route is asked, or who
calls this one and which of the callers have no login check. The filter "None
seen, but called only behind a check" lists the routes for which every caller
that was found has one.

Where Graphvein can't read a check, choose "Mark as a login check" or "Choose
the login check". A route that is meant for visitors can be marked as open on
purpose. Before you save, you see the routes that change and the lines for
graphvein.yaml. Such a mark reads "declared by you". Graphvein shows what the
code says and doesn't test it.

## Security: what to look at first

Which routes write to a table without a login check, and which files hold a
password? [Security](#/security) shows what the code and the deployment files
declare. "What to look at first" has one entry per cause, always in the same
order; the counts beside it open the tables of login checks, of passwords and
tokens, and of the ports that Compose files publish.

A password is shown by its name and its place, never by its value. A click on a
row shows the lines around the place, with stars for every value Graphvein
recognises; the logo in the row opens the file in your editor. After a change to the
file, the lines are shown again once it is indexed. Graphvein recognises passwords by their name
and form, so a place may hold something else. Passwords in examples,
documentation and tests are counted apart, and so are texts that ask to be
replaced and keys that are public by design. Each table can be saved as CSV or
JSON. Graphvein gives no score and doesn't test anything: a count of zero says
which files were read, not that nothing is there.

## Export: tables for people without Graphvein

The button with the arrow at the end of the title row of Security, API, Schema
and Decisions saves the tables of that section as an Excel workbook, CSV or
JSON; the Links tab of Architecture has one too. Choose the rows shown or all,
and look at the first rows before you save. The first sheet, "About", explains
the words, names the commit and says what Graphvein couldn't read. A file never
holds the value of a password, a folder of your computer or an editor link.

## Services: which part a route belongs to

Which service answers this route? Where the Compose files of a repository
build two or more services that have routes, each route shows its service.
Choose one to see only its routes; the choice also applies to the Explorer,
to Changes and to What Graphvein couldn't read. A folder whose service is
not known is listed by its folder.

"Name this service" gives such a folder a name. You can also list the hosts
and ports at which other code reaches it. The next index run then links
server-side calls to those addresses to its routes, marked "declared by
you". You see what changes before anything is written to `graphvein.yaml`
([configuration](../config.md)).

## Changes: what a change reaches

What did this change touch, and what depends on it? The compare chip in the
top bar picks what to compare with: the previous index, a pinned index or a
branch. [Changes](#/changes) lists what changed in the facts. The Impact tab
shows what a change reaches: the paths from a changed fact to the code that
depends on it, each with the number of its weakest step. The Depth control
(1 to 10, 3 unless you choose another) sets how many steps it follows.
"Reaches" means a path exists in the facts; Graphvein does not run your code,
so it cannot tell whether the behaviour changes.

## Architecture: the map and the chain

How do the parts connect? [Architecture](#/architecture) draws the repository
in layers: apps at the top, then the backend, the packages, the databases and
queues, the external systems and the tooling. Point at an icon to read why
Graphvein calls a component a server, a worker or a package.

Select a card to follow its links step by step; Depth (1 to 10, 6 unless you
choose another) sets how far. The arrows at a card's corner open it in place
with its routes, calls and tables. Zoom in to see more on each card. The bar
below the map counts the links by kind and says what is not linked or not read.
A repository with one component is drawn by its folders. In a project, "All"
shows every repository on one map; point at a repository in the sidebar to light
up its components.

## Schema: tables and what they rest on

What is in the database? [Schema](#/schema) shows the tables built from your
SQL and Alembic migrations and ORM models, column by column, with the routes that use
them. The Assumptions tab lists what a schema fact rests on, for example that
the committed migrations apply in order.

## Decisions: what was decided and why

Why is it built this way? [Decisions](#/decisions) lists the decision records
kept in the repository, such as ADRs and RFCs, with their status as the file
writes it. A record names the files, routes and services it is about, and the
page of a route says which decisions name it. When no record in a folder states
a status, the page asks once whether its records count as accepted. One line
says how many files of these folders are not listed, such as templates; open it
for the reasons.

## Explorer: API documentation and Try it out

What does this API accept and return? [Explorer](#/explorer) is API
documentation generated from the index. An operation opens in sections: path,
query, headers, cookies, request body and responses. What middleware reads or
answers before the handler is listed apart, with the middleware's name.
"None used in the handler" means that Graphvein read the handler and found
nothing there; a section it did not read says so.

The Spec view shows the OpenAPI document, which you can download as JSON or
YAML; several services have one document each. Try it out sends a request
to an environment you set in `graphvein.yaml` (or the project manifest),
always through the Graphvein server so its guardrails apply: a GET is sent
at once, anything else first shows you the exact request to confirm, and an
environment labelled production asks you once before any request.

## Project: several repositories as one

Is the frontend in another repository? A project indexes several
repositories together. Its link pass matches calls in one member to routes
in another; such a link is always inferred and shows what it assumes. When
more than one member could serve a call, it stays ambiguous until you
declare which one it uses. The [Project](#/project) view lists the members
and their links; it appears only when Graphvein serves a project.

## Workspace: every folder you indexed

Started with `graphvein serve` and no folder, the sidebar lists every folder
and project you indexed. Select one to switch to it, or use Add to index
another folder; once it is indexed, Graphvein offers to open it.

## The sidebar

The sidebar has one width on every section. The button beside the logo (or
`[`) collapses it to its icons, and the button under the logo expands it
again; the choice is kept in this browser. In a window narrower than about
1100 px it starts as icons, and expanding opens it over the page until you
pick a section or press Esc.

## Settings

What is configured, and where does it come from? [Settings](#/settings)
shows the values from `graphvein.yaml` and the choices kept in this browser,
each with where its value comes from. [Storage](#/settings?at=storage)
comes first: where this machine keeps indexes, with Move to put one
elsewhere and the folder new indexes go to. It is this machine's, not
`graphvein.yaml`'s, and it opens before any folder is indexed.
[Editor](#/settings?at=editor) is next: the editor the file links open (and
the repository's link template, when `graphvein.yaml` sets one). [Labels and views](#/settings?at=labels)
holds the label style and the Impact and chain depths.
[Appearance](#/settings?at=appearance) chooses light or dark colours for
this browser: System (the default) follows your operating system's setting,
also when it changes, and Light or Dark keeps that theme. The sun, moon or
monitor button in the top bar shows the same choice; each click moves to the
next one (System, Light, Dark). Colours, below it, changes the background,
borders and highlights: Ink (the default), Paper, Forest or Indigo. Methods,
call statuses and warnings look the same in all four.

## Jump to

Press Ctrl+K (Cmd+K on a Mac) to find a route, operation, table, symbol, decision or
file by name. Files and symbols open in your editor, the others in their
section. In the workspace it also lists your other folders, to switch to
one.

**Text in files** finds the lines that contain a text: a setting, an error
message, a piece of SQL. Type the text and press Shift+Enter; Shift+Enter
goes back to the names, and both results stay. The search reads the
indexed files, in production code first; the chips show tests,
documentation and generated files. The buttons beside the search box tell
upper and lower case apart, read a regular expression or stay in one folder.
Each line names the function or route around it. The matches are text, not
facts, and passwords and tokens are shown as `*` and never found. A search
stops after 10 seconds and says how many files it did not reach.

On both sides, the right arrow shows the file of the selected row beside the
list, at its line; the left arrow closes it. This browser remembers the
choice.

## What Graphvein couldn't read

What is missing from the picture? [This page](#/unread) has one row for each
cause, those that matter most first: what is missing, what it means for the
other views, and whether an answer of yours helps. Choose a row to see the few
places that matter most and the questions about them; the switch above them
shows the whole list, with the codes Graphvein stores. A short list has no
switch: it is whole at once. In every list with a file and line, the row shows two
icons under the pointer: the code icon shows the lines, and the logo opens them in
your editor.

A question you open shows the lines it is about. An answer is previewed before it is written, stays in its cause marked
"declared by you", and can be changed or removed there. An answer that fits
nothing any more has a row of its own at the top. A folder that was left out
because of its name can be brought in with "Read it".

## Found, not read

A line such as "Found, not read: Knex (58 files). Its tables and queries are not shown." names a library that your project uses and Graphvein
does not read. The number counts the files that import it; "declared in 1
manifest" means that no file was found that does. Something missing there is no
proof that there is none. The line stands on every page whose list it makes
incomplete: the [API](#/api) page, [Schema](#/schema),
[Architecture](#/architecture) and the [Overview](#/overview). Several kinds of
libraries share one line that opens. [Couldn't read](#/unread) lists every
library with its files.

A line such as "web/router.go registers routes for 120 calls in 14 files" says
that the project registers routes through its own code. Graphvein counts them,
but does not know their paths, so they are not in the list.

## Calls through wrappers

A wrapper is your own function that sends the request, such as a
`fetchData(url, options)` around `fetch`. When Graphvein can prove that
from its source, the wrapper's call sites are the client calls, and the
`fetch` inside the wrapper is a call through a wrapper: the
[Overview](#/overview) and the map name those apart ("148 client calls",
"11 more through wrappers"), and the [API](#/api) page counts both in its
total and lists the second under Wrapper. When Graphvein cannot prove it,
you can declare the function under `clients.wrappers` in `graphvein.yaml`
([configuration](../config.md)). Its call sites then link like other
client calls, each marked "assumes declared wrapper", because they rest on
your declaration and not on the code.
