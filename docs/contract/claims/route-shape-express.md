# Claim contract: Express and Next.js Pages Router API route shape

ADR 0081 (**Accepted**), section "Shape model". Rows `SH-E1`..`SH-E51`, the
assumption `SH-V1` and the default row `D` say which code forms the Express and Next.js Pages
Router API shape extractor reads and what it may claim from each. Every
claim is stored with the model of the [route shape claim
contract](route-shape.md) (rows SM-1..SM-35), which it never changes. The
Go table `routes.ExpressShapeRows`
(`internal/extract/routes/shape_contract.go`) lists the same rows in the
same order with the same titles, and `TestExpressShapeContract` keeps the
two equal and checks that the fixtures `testdata/fixtures/express-shape`,
`testdata/fixtures/express-middleware` and `testdata/fixtures/express-forms`
reach every row. How the extractor works is described in
[route shape](../../extract/route-shape.md#express-and-nextjs-pages-router-api).

## Vocabulary

- **Handler**: the route's last registration argument (Express) or the
  file's default export (Pages Router API), when it is a proven function:
  an inline function, or the function node the route links to with
  `exposes_route`.
- **Request object** (`req`, the handler's first parameter), **response
  object** (`res`, its second) and **next** (an Express handler's third).
- **Read in code**: a literal name read as `req.query.x`, `req.query['x']`,
  through a const alias (`const q = req.query`) or by destructuring
  (`const { x } = req.query`, a destructured parameter), in the handler or
  a function it passes the object to (rows SM-12, SM-13: kind
  `read_in_handler`, presence `unknown`, no type).
- **Proven call target** (row SH-E35): a function declared once in the
  file, a const arrow function or function expression, an imported
  function resolved by the module resolver, or a method of a local object
  literal const. Never a method of an instance, `this`, a parameter, a
  local binding, a library export or a name declared twice.
- **Top-level call**: a call that is the whole expression of an
  expression statement, or the whole initializer of a declarator, of a
  statement directly in the function body (an arrow function's expression
  body counts), under parentheses and `await` only. A call inside an
  `if`, a loop, a `switch`, a `try` block, a conditional or logical
  expression or a callback, or with `.then`/`.catch` on it, is not one.
- **Tested result**: a `const` declared by a top-level statement whose
  initializer is a top-level call, followed by an `if` statement directly
  in the same body whose condition is the failure test (`r.error`, a
  destructured `error`, `!r.success`, a destructured `!success`), alone or
  as an operand of `||` (an `&&` with another test, or the success test
  without `!`, is no test), and whose consequence always ends in `return`
  or `throw` (a `return`/`throw` statement, or a block whose last statement
  is one). Bindings are matched by name only when the name is declared
  once in the function. Joi results are tested by `error` only.
- **May have sent**: a method call on, a pass of, or an assignment to a
  parameter other than the one the request value is followed through
  (the response, `next`, ...), except inside a branch of an `if`
  statement directly in the body that always ends in `return` or `throw`
  and whose every use of those parameters is a send of a literal 4xx or
  5xx status or `next(err)` (code after that `if` runs only when the
  branch did not, and the branch lets no request succeed; a branch that
  may answer 1xx..3xx, or with a status not read, counts).
- **Enforced**: a validation failure stops the request before anything is
  sent. A throwing form (`parse`, `parseAsync`, `validateAsync`) is
  enforced when it is a top-level call, awaited when it returns a promise
  (`parseAsync`, `validateAsync`), with nothing that may have sent before
  it in its function, and every call of the chain that reached it is the
  same: a top-level call, awaited when the callee is `async` or declares a
  `Promise` return type, with nothing that may have sent before it. A
  tested result (`safeParse`, `safeParseAsync` awaited, `validate`) is
  enforced only in the handler itself, with nothing that may have sent
  before the call or between the call and its test (a helper's tested
  result says nothing about whether its caller stops).
- **Middleware before the route**: a middleware of the route attribute
  `mounted_middleware` (proven to run before the route: on its app or a
  router of its mount chain, registered before it, below a path that
  matches), a route argument before the handler, or an entry of
  `mounted_middleware_unknown` that names one middleware which runs or not
  (conditional registration, some mount chains only, an order or a path not
  proven). An array counts as its elements.
- **Repository middleware**: a middleware that is one proven function: an
  inline function, a name or a member of an object literal bound to one, an
  import, a CommonJS export (`const { f } = require('./m')`,
  `require('./m').f`, `module.exports = f`), the one function a proven
  factory returns (`requireRole('admin')`), or a member of the object one
  returns (SH-E48). One whose `length` is 4 or more (the parameters before
  the first default or rest parameter) is an error handler: Express never
  calls it for a request without an error, and it is skipped.
- **May pass the request on before or after** a use of the response: a call
  or a pass of `next` that may run on either side of it. Two uses in the two
  branches of one `if` or ternary exclude each other; a `return` or `throw`
  ends its branch, or its callback only. Code in a nested function may run
  at any time after it is written, a loop may run its body again, a catch
  clause may follow everything in its `try` block but a call that ends the
  block, and a finalizer follows all of it. `next(new E())`, `next(e)` with
  the parameter of the catch clause around it or a const bound to a new
  object, `next('route')`, `next('router')` and `promise.catch(next)` do not
  reach the handler.
- **Leaves the response as written** (row SH-E39): of the response, a
  function uses only `res.locals` and names Express and Node do not define;
  reads; response headers other than Content-Type; listeners of `finish`,
  `close` and `error`; a send, a status or a Content-Type for which the
  request may not be passed on before or after; and passes to a proven
  function, or a call of a library of the table, that does the same. Anything
  else **may change the response**: a status or a Content-Type of a request
  that is passed on, a member Express or Node defines written, bound, passed
  on or called through another name, any other response method, the response
  held as a value, or reached through `req.res`, `arguments`, a rest
  parameter or a default. So does an entry that is not one known middleware:
  a conditional expression, a variable or a list changed after its
  declaration, a list not read, an earlier route handler or router, a
  function that receives the app or router. A middleware that never passes a
  request on ends it: no response of the handler is claimed.

## Claim contract

| Row | Title | Forms read | Claim | Not claimed |
|---|---|---|---|---|
| SH-E1 | Express path parameters from the route template | every `{name}` and `{*name}` of the route's composed paths (`paths` attribute, T028) | `path` item: declared, kind `fact`, required, type string; `{*name}` an array of strings under Express 5; section `complete` with the template as evidence when every path has the same names and no optional segment | a name in some paths only, an optional segment, an unnamed wildcard (`{*}`): `partial`; a `{*name}` under Express 4 or an unknown major has no type |
| SH-E2 | a template without parameters | composed paths without `{` | `path` `provably_none`, evidence the template (kind `fact`) | no composed path: `not_read` |
| SH-E3 | Pages Router API path parameters from the file name | `[name]` and `[...name]` segments (route template `{name}`, `{*name}`) | as SH-E1; a catch-all is an array of strings | an optional catch-all `[[...name]]`: `partial`, no item |
| SH-E4 | query names read | `req.query.x`, `req.query['x']`, aliases, destructuring, `req.query.x.f()` | `query` item `read_by_handler`, kind `read_in_handler` | a computed key (SH-E6) |
| SH-E5 | Pages: a query name that is a dynamic segment | `req.query.id` where `id` is a path parameter of the Pages route | nothing in `query` (Next.js puts path parameters in `req.query`; the path item stands) | |
| SH-E6 | a request object read as a whole | `req.query[k]`, `{...req.body}`, `Object.keys(req.query)`, `req.query` passed to an unread function, a destructuring rest element; `req.body = ...` (the request object or a parameter holding it reassigned), `req.body.x = ...` | a gap (`whole_value`, `written`) of the section (`partial` or `not_read`); a section whose object is reassigned keeps no name read, a field written keeps no read of that field | no item |
| SH-E7 | header names read | `req.get('X')`, `req.header('X')` (Express), `req.headers['x']`, `req.headers.x`, `req.headers.get('x')` | `header` item, kind `read_in_handler`; names compare case-insensitively | a name not a string literal: reason only, for the cookies too; `req.get('Cookie')` is a read of the cookies as a whole, no header item; a `req.headers` key with an upper-case letter: a note (Node lowercases the keys of `req.headers`, so the read never matches), no item |
| SH-E8 | cookie names read | `req.cookies.x`, `req.signedCookies.x` when `cookie-parser` is mounted before the route (proven `mounted_middleware` or a route argument); Pages Router API always (Next.js parses cookies) | `cookie` item, kind `read_in_handler` | |
| SH-E9 | cookies without a proven cookie parser | cookie reads on an Express route without SH-E8's parser | nothing; `cookie` stays `not_read` with the reason | |
| SH-E10 | body fields read | `req.body.x`, aliases, destructuring | one body variant of kind `read_in_handler`, content type null, an object whose fields have presence `unknown` and type `unknown` | |
| SH-E11 | a body passed on changed | `f({...req.body, x})`, `f(req.body.article)` to a proven function | chain stop `transformed` with the site; the section is `partial` | the callee's reads |
| SH-E12 | zod parse | `S.parse(req.body)`, `S.parseAsync(req.query)` with `S` a zod schema resolved in the repository (SH-E20), enforced | body: a variant of kind `fact` with the schema; query: one declared `fact` item per field with its presence and type | `S` not resolved: an ordinary call (SH-E35); not enforced (not a top-level call, `parseAsync` not awaited, after a call that may have sent, reached through such a call or an `async` callee not awaited): SH-E19 |
| SH-E13 | zod safeParse with the result tested | `S.safeParse(req.body)`, `S.safeParseAsync(...)` (awaited) whose result is tested in the handler, nothing that may have sent before the test | as SH-E12 | result not tested, tested in a called function, or a call that may have sent before the test: SH-E19 |
| SH-E14 | Joi validate with the error tested, validateAsync | `S.validate(req.body)` with a tested result, `S.validateAsync(req.query)` enforced as SH-E12 says, `S` a Joi schema (SH-E21) | as SH-E12; with a second (options) argument every presence and `additional` become `unknown`; a body schema whose root is not `required()` gives its top-level fields presence `unknown` with a note (Joi accepts `undefined`, which `req.body` is without a body), except on an Express 4 route with a proven `express.json`/`bodyParser.json` before it (it sets `req.body` to `{}`); on an Express route with no proven body parser such a schema is not enforced (SH-E19) | `Joi.assert`, `Joi.attempt`: not read; the options are not read, so convert is never proven off by them |
| SH-E15 | celebrate on the route | `celebrate({ body: S, query: S })` (also `[Segments.BODY]`, `[Segments.QUERY]`) as a route argument before the handler | as SH-E12 with `additional` unknown (celebrate's options are not read); with a second (Joi options) argument every presence becomes `unknown` too; the body root rule of SH-E14 applies | `params`, `headers`, `cookies` segments |
| SH-E16 | express-validator chains on the route | `body('x')...`, `query('x')...`, `header('x')...` as route arguments | the top-level name read (kind `read_in_handler`), never typed or required (a chain enforces nothing without `validationResult`) | `check()`, `param()`, `cookie()`, wildcards |
| SH-E17 | Request and RequestHandler type arguments | `req: Request<P, ResBody, ReqBody, Query>` on the handler, `const h: RequestHandler<P, ResBody, ReqBody, Query>`, both imported from `express` | `ReqBody`: a body variant of kind `intended`; `Query`: query items of kind `intended` (presence `optional` for `?`, else `unknown`) | `P` (path parameters are strings), `ResBody`; `any`, `unknown`, `{}`, generics |
| SH-E18 | type assertions and typed callee parameters | `req.body as T`, `const b: T = req.body`, `f(req.body)` with `f(input: T)` proven | a body variant (or query items) of kind `intended` | as SH-E17 |
| SH-E19 | a validation that is not tested or not enforced | SH-E13/SH-E14 forms whose result is not a tested result; SH-E12..SH-E15 forms that are not enforced | untested: nothing; not enforced: the schema as an item of kind `intended` (required presence becomes `unknown`); a note in the reason | |
| SH-E20 | zod schema forms | `z.string()`, `z.number()`, `z.int()`, `z.boolean()`, `z.null()`, `z.literal(v)`, `z.array(S)`, `S.array()`, `z.object({...})`, `z.strictObject`, `z.looseObject`; modifiers `optional`, `default`, `nullable`, `nullish`, `int`, `strict`, `passthrough`, `strip`, `loose`, `extend({...})`, `partial()` and the checks that keep the type (`min`, `max`, `email`, `uuid`, `regex`, `refine`, ...) | the schema; a field without `optional`/`default`/`nullish` is required; `z.object` allows other keys (zod strips them) | every other factory or modifier (`enum`, `union`, `transform`, `coerce`, `pick`, ...): type `unknown` with a reason, presence `unknown` |
| SH-E21 | Joi schema forms | `Joi.string()`, `number()`, `boolean()`, `array().items(S)`, `object({...})`, `object().keys({...})`; modifiers `required`, `exist`, `optional`, `forbidden`, `strip`, `default`, `strict`, `integer`, `valid(...)`, `insensitive`, `allow(null)`, `empty(null)`, `allow('')`, `empty('')`, `unknown()` and the checks that keep the type (`min`, `max`, `email`, `description`, ...) | the schema; presence: the last of `required`/`exist` (required) and `optional` in the chain, else optional (`default` keeps it, `forbidden`/`strip` make it unknown); an object forbids other keys unless `unknown()`; `number()` and `boolean()` are typed only with convert off, by `strict()` on the schema or an ancestor (Joi converts `"5"` and `"true"` by default), else type `unknown` with the reason; `empty(null)`: not nullable on a required key, nullable on an optional one, type `unknown` when presence is not known (options passed and no explicit presence) | as SH-E20; `valid(...)` with `insensitive()`: type `unknown`; `empty(...)` of another value: type `unknown` |
| SH-E22 | TypeScript types as models | interfaces and type aliases declared at the top level of a repository file (followed through imports): properties of type string, number, boolean, null, string/number/boolean literals, arrays, object literals, unions of a type with null/undefined or of literals, other such types | a model of the item's kind (`intended` or `returned`) referred to by `ref`; a `?` property, or one whose type is a union with `undefined`, is optional, others `unknown`; only `null` makes a type nullable | generic, extended or open types, `Date`, other unions: type `unknown` with a reason |
| SH-E23 | a send with a literal status | `res.status(n).json(v)`, `.send(v)`, `.end()`, `.jsonp(v)`, `.render(...)`, with chainable `set`, `header`, `type`, `cookie`, ... between; `n` from 200 to 599 | a response `n` of kind `read_in_handler`; `json` claims `application/json` except for 204 and 304, and on Express only when no `type`, `contentType` or `set`/`header`/`setHeader`/`append` of Content-Type (or of a name not read) occurs in the chains read and no middleware before the handler may change the response (Express's `json` keeps a Content-Type already set; Next.js's sets its own); calls after the sending method are ignored, as Express ignores them | 1xx: SH-E31; otherwise the content type is null with a note |
| SH-E24 | sendStatus | `res.sendStatus(n)` | a response `n`, body not read (empty for 204 and 304) | |
| SH-E25 | a send without a status | `res.json(v)`, `res.send(v)`, `res.end()` | a response `200` only when no `res.status(n)` alone (before or after the send), no `res.statusCode =` and no unproven call of the response exists in the chains read, the response is not reached through the request (`req.res`, `res.req.res`), no method of it is taken, replaced or called by a computed name, and no middleware before the handler may change the response (SH-E39) | otherwise a gap: `status_elsewhere`, or `middleware_changes`, which names the middleware and the lines; then no response of the handler claims a body or a content type either. `res.json(a, b)`, `res.jsonp(a, b)`, `res.send(a, b)` and `res.send(<number>)`: Express 4 reads a status from them, so `status_not_read`. After `res.writeHead(...)` no send without a status is 200, and a status set where a part of the response is always written before is not read |
| SH-E26 | redirect | `res.redirect(url)`, `res.redirect(n, url)` | `302` (Express) or `307` (Pages Router API), or `n` | |
| SH-E27 | response bodies written in the call | `json({...})`, `send({...})`: the literal's keys; `send()`, `end()` without an argument, status 204 or 304: an empty body | an object whose fields have presence and type `unknown` (nested literals read the same way); empty: schema `null` | a literal that defines `toJSON`: type `unknown`; other values: schema null (not read); `end()` in a handler that calls `write`, `writeHead` or `flushHeaders`: schema null. A repository that sets the application setting `json replacer` claims no body `res.json` writes |
| SH-E28 | the declared return type of a proven callee | `const v = await f(...); res.json(v)` with `f` a proven function with a declared return type (`Promise<T>` read as `T`) | a second response item at the same status of kind `returned` with the type's schema (SH-E22) | `any`, `unknown`, an unresolved type |
| SH-E29 | thrown errors and next | `throw`, `next(err)`, `next()` in a function read for the response | a note: the status comes from error handling (not read) | |
| SH-E30 | the response passed to a proven function | `helper(res)` | followed (SH-E35); its sends count as the route's | |
| SH-E31 | a status not read | `res.status(code)` with a non-literal, a 1xx or out-of-range code | no item; a note in the reason | |
| SH-E32 | a mounted OpenAPI validator | `express-openapi-validator`'s middleware mounted before the route (H9) | a note on the request sections that the committed spec decides the request shape; nothing is taken from it here (SH-O) | |
| SH-E33 | body parsers | `express.json()`, `express.urlencoded()`, `bodyParser.*` mounted before the route or as a route argument | a note on `body`; the content type is never claimed (null) | |
| SH-E34 | Pages Router API routes serve every method | `req.method` branches of a Pages Router API handler | one shape for the route (method `ANY`): the reads of every branch together, with a note; Next.js parses the body unless the file's `config.api.bodyParser` says otherwise (noted) | per-method shapes |
| SH-E35 | call following through proven targets | the request, one of its objects (`req.body`, `req.query`, ...), the response or `next` passed as an argument | the callee is read with the same rows (`routeshape.Follow`, depth limit `index.shape_depth`); the chains are stored | unproven targets stop with `unresolved`, `ambiguous` or `external` |
| SH-E36 | a handler that is not a proven function | a wrapper call that no row reads, an unresolved name | the path section, and what the middleware before the handler reads and answers (SH-E40, SH-E41): those sections are `partial`; every other section `not_read`; the gap `handler_not_read` names the expression | |
| SH-E37 | a section in which nothing is used | no read of the query, headers, cookies or body in the handler and in every function it passes the request or that value to, all of them followed to their end | state `none_found` (SM-31): "None used in the handler. Code that runs before it may still read some.", and "None used in the handler or the middleware before it." when every middleware before the route was read to its end and none reads the section | never `provably_none`; `not_read` stays when the request leaves in a form not read: as a value (`{ req }`, an array, a returned value), through `arguments`, a computed key, a method of no known meaning, a rest parameter, `eval`, `res.req` (also in a function the response is passed to), a member that shows part of the section (`req.originalUrl` the query, `req.ip` a header, `req.headers.cookie` a cookie), an unproven call. Express's own reads are not middleware |
| SH-E38 | library middleware of the closed table | a call of a package of the table below (or the export itself), also inside a repository middleware (`passport.authenticate('jwt')(req, res, next)`) | the handler's response stays as written; a status the table lists is a response of kind `read_in_middleware` at the registration | an option with which it never passes a request on (`successRedirect` of `passport.authenticate`) ends it: 302 and no response of the handler; options that change it: a function given for a listed option must itself leave the response as written (SH-E39), a refused option or options that are no object literal may change the response; a library of no row: SH-V1 |
| SH-E39 | repository middleware that leaves the response as written | a repository middleware as defined above | the handler's statuses, bodies and content types are claimed as without it | a middleware that may change the response: the handler's statuses written in the code stand alone, without a body or a content type (gap `middleware_changes` with the names and lines); they are withheld too when it writes `status`, `statusCode`, `writeHead`, `end` or `sendStatus` of the response, or calls `writeHead`; one that never passes a request on, itself or through the function it gives `next` to: no response of the handler (gap `middleware_ends`). When such a middleware may not run, it is one that may change the response. TypeScript's `this` parameter is no parameter. The depth limit applies. An app whose response the repository itself patches (`app.response.json = ...`; its routes and those of the apps and routers mounted below it, every route for `express.response`), or that a function of the repository calls after changing the response, is read the same way |
| SH-E40 | names read in middleware | rows SH-E4, SH-E7, SH-E8, SH-E10 in a repository middleware and the functions it calls; a zod or Joi schema it runs names its fields | an item of kind `read_in_middleware`, access `read_by_dependency`, presence `unknown`, no type; the first chain step is the registration with the middleware's name; one item per name (the first middleware that reads it), one body per middleware | never required, typed or `declared`; never a security scheme (a middleware that reads `Authorization` is only that); static types |
| SH-E41 | responses sent in middleware | rows SH-E23..SH-E27, SH-E30 in a repository middleware | a response of kind `read_in_middleware`, one per middleware, status and content type; the same line through a second registration that may not run adds none | statuses of errors it throws or passes to `next`: one note names the middleware |
| SH-E42 | middleware that may not run | an entry of `mounted_middleware_unknown` that names one middleware or a spread list; a middleware that reads the request's method or path itself; a send of the handler in a branch (or after one that leaves the function) when the handler, or a function on the way to the send, reads the method or address or asks one that does, and one in a branch whose condition uses `req.params` itself (not what a call gave for it) | its items carry a `condition` saying why. A send of the handler that no request of the route reaches is left out: a branch on `req.method`, `req.originalUrl`, `req.url`, `req.path` (`===`, `startsWith`, a list's `includes`, `split('?')[0]`, through a const, `&&`, `\|\|`, `!`) or on a path parameter, compared with the method, the templates and the parameters of the route | nothing is left out when code of the repository writes `req.url` or the member compared, for a route of every method, or when the route's mounts are not all known; a middleware after the route, below another path, or in a sibling router: nothing; nor one a test file registers on an app of its own that mounts the router |
| SH-E43 | request values written in middleware | `req.body.x = ...`, `req.query = ...` in a repository middleware | a field written and not read before is not claimed as read by the handler; a value replaced as a whole keeps the handler's names with a note naming the middleware | |
| SH-E44 | param callbacks | `app.param('id', f)`, `router.param('id', f)`, for a parameter of the route's path or of a path that mounts its router (route attribute `param_callbacks`) | `f` is read like a middleware that runs before the route, whatever its length | a name that is not read: `f` may run (SH-E42) |
| SH-E45 | steps chained on one route | `route(p).all(a).get(b)`, `route(p).get(a).get(b)` | the steps before the handler's that run for its method are middleware of the route, in chain order; a spread list (`...list`) and a list in a list count as their elements | a list changed after its declaration (`list.push(f)`), or not read: it may change the response |
| SH-E46 | strings sent | `send('text')`, `json('text')`, a template string, a `const` of the function bound to one | a body of type string; `send` claims `text/html` as Express sets it, under the rules of SH-E23; for `send` of an object literal `application/json` | `end('text')`: no content type; a constant of the module: not read |
| SH-E47 | every place that sends a response | sends of the same status, content type and kind | one item; the first place in `file` and `line`, the others in `also` (SM-34) | |
| SH-E48 | functions a factory makes | `const x = f(...)` and `x.list`, or `const { list } = f(...)`, where `f` is one proven function, not async, whose only return is an object literal that binds `list` to a function written in `f`; `g(...)`, or a const bound to it, where every return of the proven function `g` is one function written in it, or its only return a call of such a function (`(options) => make(options, deps)`); through imports, CommonJS exports and packages of the workspace | the function is read as the handler or the middleware. What is read through a module alias (row MA-3 of `docs/lang/typescript-structure.md`) stays a fact: if the alias did not hold, the module would not load and nothing would answer, so no response shown would be another one. When the returns of a middleware's factory give several functions, each is read, with the condition "pick(on) may return a different middleware" | a member bound to anything else (a call, a function outside `f`), written before a spread, or of an object the file writes to; a handler whose factory returns several functions or objects; `await f(...)`. a function the factory assigns again (`h = wrap(h)`) |
| SH-E49 | functions that receive the app | `setup(app)`, `setup(router)` before the route, or in an order that is not known, where `setup` is one proven function that uses the app only to register middleware with `use`, to read or write settings and `locals`, or to pass it to another such function | the middleware it registers for a path the route may have, read like the others with the condition "it is registered inside the function setup, which may skip it"; a Node module (`http.createServer(app)`) registers nothing | a route registered there whose path and method may match, a router or a list registered there, the app under another name, in a callback or called by a computed name, a function of a package; an app or router given away otherwise (`new Server(app)`, an element of a list, the value of a member assignment, an app in an object literal): it may change the response. A test file that receives the app says nothing about the served app (DA-E7) |
| SH-E50 | packages of the workspace read through their build | a route whose reading stops at a function of a workspace package whose entry is a build output the checkout does not hold, when rows WS-1 and WS-2 of `docs/lang/typescript-structure.md` name the output's source | the route is read a second time with that source in place. What only this reading finds is inferred, confidence 0.3, with the assumption `WS-V1` and the build configuration it rests on; every fact of the first reading stays as it is, but a response of it that the second reading no longer has (a middleware of the package never passes a request on, or may replace the status) is dropped, and one whose content type or body only the second reading knows is taken from it | a build outside rows WS-1 and WS-2; a section that only the second reading finds unused keeps the state of the first |
| SH-E51 | a wrapper around a handler or a middleware | `W(h)`, also through a const or an export. `W` is one proven repository function, not async, with one plain parameter it never assigns, whose body only returns one function written in it. That function has the parameters `(req, res, next)`, or one rest parameter; it calls `h` exactly once, not in a branch, a loop or a callback, with its own three parameters in that order or the spread rest parameter; it uses `req` and `res` nowhere else than in the `catch` clause around the call or the callback of `.catch` on it, and `next` only there, as `.catch(next)` or `next(e)`. Or `W` is the module of `express-async-handler` (all its releases, 0.0.1 to 1.2.0, read). `h` is a proven function | `h` is the handler or the middleware, with `W` as a step of its chain. A literal status sent where the wrapper handles an error is a response too, without a content type when `h` may set one. Whether the wrapper is an error handler depends on its own parameters, not on those of `h` | in the error part a send without a status (`h` may have set one) and a status that is not sent claim nothing. Any other wrapper is read as written, and `h` is not read: a status or a type set before the call, the returned value sent, a call without `next` or followed by `next()`, an async `W`, a second argument, a wrapper inside another, `fn.call`, a package not named here |
| SH-V1 | assumption: middleware leaves the response as it is | a middleware that is an export of a package outside the repository, or what a call of one returns; a repository middleware that gives the response to one, and in which nothing that was read may change it, wherever `next` is called; the package is declared in a `package.json` at or above the file and is no package of the repository, `express` or a Node module | "<middleware> doesn't change what this route sends" (SM-33): one assumption names all such middleware of the route; a response sent after them is inferred with confidence 0.3, with its status, content type and body; a response an earlier middleware sends rests on those before it only | no assumption when any middleware of the route may change the response: SH-E39 applies, a status written in the code alone; when a function of the repository given to the package does: as an option at any depth, in either arm of a condition or of `\|\|`, `&&` and `??`, in a spread, bound, or returned by a call of a repository function; when an options object is changed after its declaration, or written with a type assertion; for `on-headers`, `express-mung`, `express-interceptor`, `http-proxy-middleware`, `express-http-proxy` and `method-override` |
| D | anything no row covers | other response methods (`download`, `sendFile`, `format`, ...), `req.param()`, registration type arguments | not stored: the section stays `not_read` or `partial` with a reason | |

## Library middleware

The closed table of row SH-E38 (`routes.MiddlewareLibraries`, kept equal by
`TestMiddlewareLibraries`). Each entry was read from the package's published
source at the release named and run by the oracle under Express 4.21.1 and
5.1.0. `passes`: it never answers, or only with an error it passes to
`next`; a request it passes on reaches the handler with no status and no
Content-Type set and Express's own response methods. `answers`: it may also
answer the request itself. `unread`: it changes what the route sees. An
export written `().single` is a method of what calling the module returns.
"Reads" are the request sections it reads; a route with it is not said to
have none used before the handler there. The libraries read for other rows
(body parsers, cookie-parser, cors, helmet, morgan, compression, celebrate,
express-validator, express-openapi-validator) pass requests on too.

| Package | Export | Audited | Effect | Statuses | Reads | Options that receive the response | Refused options | Note |
|---|---|---|---|---|---|---|---|---|
| `express-pino-logger` | `default` | 7.0.0 | passes |  | query, header, cookie | `customProps`, `genReqId` |  |  |
| `pino-http` | `default` | 11.0.0 | passes |  | query, header, cookie | `customProps`, `genReqId` |  |  |
| `pino-http` | `pinoHttp` | 11.0.0 | passes |  | query, header, cookie | `customProps`, `genReqId` |  |  |
| `express-winston` | `logger` | 4.2.0 | passes |  | query, header, cookie, body | `ignoreRoute` |  |  |
| `express-winston` | `errorLogger` | 4.2.0 | passes |  |  |  |  | an error handler: not called for a request without an error |
| `response-time` | `default` | 2.3.4 | passes |  |  | the argument |  |  |
| `express-request-id` | `default` | 3.0.0 | passes |  | header |  | `headerName` |  |
| `cls-rtracer` | `expressMiddleware` | 2.6.3 | passes |  | header |  | `headerName` |  |
| `express-http-context` | `middleware` | 2.0.1 | passes |  |  |  |  |  |
| `express-prom-bundle` | `default` | 8.0.0 | passes |  | query |  | `metricsPath` | answers /metrics itself: not read for a route of that path |
| `express-session` | `default` | 1.18.2 | passes |  | header, cookie |  |  |  |
| `cookie-session` | `default` | 2.1.1 | passes |  | header, cookie |  |  |  |
| `connect-flash` | `default` | 0.1.1 | passes |  |  |  |  |  |
| `passport` | `initialize` | 0.7.0 | passes |  |  |  |  |  |
| `passport` | `session` | 0.7.0 | passes |  | header, cookie |  |  |  |
| `passport` | `authenticate` | 0.7.0 | answers |  | query, header, cookie, body |  |  | the statuses it answers with depend on the strategy |
| `express-jwt` | `expressjwt` | 8.5.1 | passes |  | query, header, cookie, body |  |  | passes a 401 error on for a missing or refused token |
| `express-oauth2-jwt-bearer` | `auth` | 1.6.1 | passes |  | query, header, cookie, body |  |  | passes a 401 or 400 error on for a missing or refused token |
| `express-basic-auth` | `default` | 1.2.1 | answers | 401 | header |  |  |  |
| `express-rate-limit` | `default` | 8.2.1 | answers | 429 | header | `skip`, `keyGenerator`, `limit`, `max`, `message` | `handler` | the option `statusCode` replaces the status |
| `express-rate-limit` | `rateLimit` | 8.2.1 | answers | 429 | header | `skip`, `keyGenerator`, `limit`, `max`, `message` | `handler` | the option `statusCode` replaces the status |
| `express-slow-down` | `default` | 3.0.1 | passes |  | header | `skip`, `keyGenerator`, `delayAfter`, `delayMs`, `maxDelayMs` |  |  |
| `express-slow-down` | `slowDown` | 3.0.1 | passes |  | header | `skip`, `keyGenerator`, `delayAfter`, `delayMs`, `maxDelayMs` |  |  |
| `connect-timeout` | `default` | 1.9.1 | passes |  |  |  |  | passes a 503 error on when the time is over |
| `csurf` | `default` | 1.11.0 | passes |  | query, header, cookie, body |  |  | passes a 403 error on for a missing token |
| `hpp` | `default` | 0.2.3 | passes |  | query, header, cookie, body |  |  |  |
| `express-mongo-sanitize` | `default` | 2.2.0 | passes |  | query, header, cookie, body |  |  | throws under Express 5, whose req.query has no setter; Express 4 only |
| `multer` | `().single` | 2.0.2 | passes |  | header, body |  |  |  |
| `multer` | `().array` | 2.0.2 | passes |  | header, body |  |  |  |
| `multer` | `().fields` | 2.0.2 | passes |  | header, body |  |  |  |
| `multer` | `().none` | 2.0.2 | passes |  | header, body |  |  |  |
| `multer` | `().any` | 2.0.2 | passes |  | header, body |  |  |  |
| `nocache` | `default` | 4.0.0 | passes |  |  |  |  |  |
| `request-ip` | `mw` | 3.3.0 | passes |  | header |  |  |  |
| `express-useragent` | `express` | 1.0.15 | passes |  | header |  |  |  |
| `express` | `static` | 4.21.1, 5.1.0 | answers |  | query, header |  |  | answers when a file matches the path |
| `serve-static` | `default` | 1.16.2 | answers |  | query, header |  |  | answers when a file matches the path |
| `serve-favicon` | `default` | 2.5.1 | passes |  |  |  |  | answers /favicon.ico itself: not read for a route of that path |
| `method-override` | `default` | 3.0.0 | unread |  |  |  |  | changes the request's method |

## Hazards

- H9 (a global spec validator and body parser decide the request shape):
  SH-E32 and SH-E33 note them; nothing is claimed from the spec here.
- H10 (TypeScript generics are not runtime checks; Joi and zod are): the
  two evidence levels are separate items, `intended` (SH-E17, SH-E18) and
  `fact` (SH-E12..SH-E15), never merged (SM-15).
- H11 (statuses from thrown errors and error middleware): SH-E29 keeps the
  responses section `partial` with the reason.
- H12 (a field read in one branch is not required): names read are never
  required (SH-E4, SH-E10).
- H13 (the whole body merged into other state): SH-E6, SH-E11.
- Express 5 makes `req.query` a getter (assignments to it do not change
  it) and parses query strings with the simple parser (Express 4: `qs`,
  nested keys): names read are top-level keys in both, and no type is
  claimed for them.
- H15 (`{id: string}` type arguments are names, not types): SH-E17 does
  not read `P`; path parameters are strings from the template.

## Oracles

`scripts/oracle/express_shape` (opt-in, never run by CI; its README says
how) runs on the fixture only, with pinned packages: zod 4
`z.toJSONSchema(S, { io: "input" })` and Joi `describe()` for the fixture
schemas against the stored fields, types and presence; the TypeScript
compiler for every type the store labels `intended` or `returned`; and
the fixture served on 127.0.0.1 by Express 4.21.2, Express 5.1.0 and
Next.js 15.5.4's `apiResolver`. The served apps answer a known-valid
request per route and, for every `fact` schema, requests that must be
refused (each required field missing, each typed field of the wrong kind
or a value Joi or zod would convert, `null` for a field that is not
nullable, an extra key where extra keys are forbidden, no body where a
top-level field is required) and requests that must be accepted (an
optional field missing, `null` for a nullable field); every claimed
status must be observed and every claimed content type must match. The
results are in the T029 SH-E task record (internal).

`scripts/oracle/express_shape/forms` (opt-in, rows SH-E23..SH-E51 and
SH-V1) serves the fixture `testdata/fixtures/express-forms`, 695 routes that
each hold one form, under both majors: every response claimed must be
observed with its status, content type and body fields, and a section with
nothing used must not come back in an answer.

`scripts/oracle/express_shape/middleware` (opt-in, rows SH-E37..SH-E43)
serves the fixture `testdata/fixtures/express-middleware` with the real
packages under Express 4.21.1 and 5.1.0 and records every read of the
request's query, headers, cookies and body with the line, or the package,
that made it. Every claimed status must be observed with its content type
and body keys; every name claimed must be read at its line; a `none_found`
section must see no read by the fixture, and none by a library either when
it says "or the middleware before it"; and a route whose handler's response
is withheld must answer at least one request otherwise.
