// What site/tools/pictures.cjs takes: the repositories at their pins, and
// one entry per picture, transcript and clip with the texts the website
// shows for it.
//
// A picture (scenes):
//   name        the file's name without its theme (-light.png, -dark.png)
//   repository  the entry of `repositories` it is taken on
//   take        opens the view; the steps are in the class View
//   crop        what a page shows: selectors whose boxes are joined, or a
//               box in source pixels; without it the whole window
//   margin      CSS pixels around those elements, 10 unless given
//   expect      words the texts below rely on. pictures.cjs fails when one
//               is not on the picture: then look at it and edit both.
//   caption, alt, shown   the texts of content/media.json
//   page, section         for a new picture: the feature page it goes to
//   demo        a picture of an edit made for it; the caption says so
//   view        another window size, for a close-up
//   group       the group of features.json the close-up stands for (home page)
//   spare       taken, but not put into the website
//   readme      a picture of the README (docs/images), light only
//
// A transcript with `terminal` answers the command's question; its home folder
// is made for it and shown by a made-up path.
//
// Texts say what the picture shows, with the numbers on it.
'use strict';

const github = (slug, commit, name) => ({ name: name || slug.split('/')[1], url: `https://github.com/${slug}.git`, commit });

// Compose without the service `user`: what a repository looks like whose
// deployment files do not name one of its services.
const withoutUserService = (r) => {
  const text = r.read('docker-compose.yaml');
  const out = text.replace(/^ {2}user:\n(?: {4}.*\n|\n)+/m, '').replace(/^ {6}- user\n/m, '');
  if (out === text) throw new Error('docker-compose.yaml has no service user');
  r.write('docker-compose.yaml', out);
};

const replaceOnce = (file, from, to) => (r) => {
  const text = r.read(file);
  if (text.split(from).length !== 2) throw new Error(`${file}: the line of the demo edit is not there once`);
  r.write(file, text.replace(from, to));
};

const repositories = {
  owncast: { label: 'owncast', members: [github('owncast/owncast', 'b2c4e69553f87884c856a1a71147fe8138d21cc3')] },
  conduit: {
    label: 'react + axum (project "conduit-rust")',
    project: 'conduit-rust',
    members: [
      github('yurisldk/realworld-react-fsd', '969709a379b13935b4e1caae0ad8cad548e5879a', 'react'),
      github('launchbadge/realworld-axum-sqlx', 'f1b25654773228297e35c292f357d33b7121a101', 'axum'),
    ],
  },
  gh: { label: 'cli/cli (gh)', members: [github('cli/cli', 'aec38089147ae38264668843fa6126022c56a0e4')] },
  slack: { label: 'slack-mcp-server', members: [github('korotovsky/slack-mcp-server', 'b88c0de3f706f4f07337c9eda7133c736d1c9524')] },
  kaneo: { label: 'kaneo', members: [github('usekaneo/kaneo', 'b832ab6ab2feac06e3e2a1bca91a468f11418fc5')] },
  umami: { label: 'umami', members: [github('umami-software/umami', '559e3c607c23d2c72d9bd4f6481bda428255323c')] },
  memos: { label: 'memos', members: [github('usememos/memos', '051ece474152e12cf54a28c0b2af8eca07816421')] },
  minifluxEdit: {
    label: 'miniflux',
    members: [github('miniflux/v2', 'b31f7867f4a1ad9b4abfcebd376c94cecf5f1942', 'miniflux')],
    demoEdit: replaceOnce('internal/storage/feed.go', 'func (s *Storage) RemoveFeed(userID, feedID int64) error {\n', 'func (s *Storage) RemoveFeed(userID, feedID int64) error { // demo edit\n'),
  },
  ollama: { label: 'ollama', members: [github('ollama/ollama', '49c304e6be2147c017e0e392277e0128dec47355')] },
  crates: { label: 'crates.io', members: [github('rust-lang/crates.io', '4e6ac5a46387d41656746507e0b6d7b5d863cddf')] },
  robotshop: { label: 'robot-shop', members: [github('instana/robot-shop', '55292e2199f2fb00a165b1f7d3045fe7f8922038')] },
  robotshopUnnamed: { label: 'robot-shop', members: [github('instana/robot-shop', '55292e2199f2fb00a165b1f7d3045fe7f8922038')], before: withoutUserService },
  openwebui: { label: 'open-webui', members: [github('open-webui/open-webui', 'f8e9e6cef585b4bb83029d717ac4bef47ddb2a28')] },
  seerr: { label: 'seerr', members: [github('seerr-team/seerr', '8331f36c919cf4af79ece4d308434fd8d7002390')] },
  fastapi: { label: 'fastapi', members: [github('fastapi/full-stack-fastapi-template', '1762adac607a1b29cfc4da129557780beea71616', 'fastapi')] },
  // The same repository with an overview page that an agent wrote.
  fastapiPage: { label: 'fastapi', members: [github('fastapi/full-stack-fastapi-template', '1762adac607a1b29cfc4da129557780beea71616', 'fastapi')], overview: 'fastapi-overview.json' },
  fastapiEdit: {
    label: 'fastapi',
    members: [github('fastapi/full-stack-fastapi-template', '1762adac607a1b29cfc4da129557780beea71616', 'fastapi')],
    demoEdit: replaceOnce('backend/app/api/routes/items.py', '    item = Item.model_validate(item_in, update={"owner_id": current_user.id})\n', '    item = Item.model_validate(item_in, update={"owner_id": current_user.id})\n    item.title = item.title.strip()\n'),
  },
  hoppscotch: { label: 'hoppscotch', members: [github('hoppscotch/hoppscotch', '55908a76a1d0555c9bbb5d74244c14173df95b06')] },
  dokploy: { label: 'dokploy', members: [github('dokploy/dokploy', '3c6d5f611389fdb0eeab9e13285ae3d6828800c0')] },
  wacrm: { label: 'wacrm', members: [github('ArnasDon/wacrm', 'd5b642f01c03696e4fa9b886e89721cfa82b1ba5')] },
  ris: { label: 'ris-backend-service', members: [github('digitalservicebund/ris-backend-service', '9ac2fc31fa87d7c1e116e090a7b41e2c42c99736')] },
  cap: { label: 'Cap', members: [github('CapSoftware/Cap', '540de8a3ab9f6bf9b8908f701ac8d14b70ae03e5', 'cap')] },
  upscayl: { label: 'upscayl', members: [github('upscayl/upscayl', 'a00d55fee90e0f9435d5eaa86e76700df8199af8', 'upscayl')] },
  langflow: { label: 'langflow', members: [github('langflow-ai/langflow', '504c02fc47e76087b82b0e7cbe4186e9cdd916d4')] },
  langflowEdit: {
    label: 'langflow',
    members: [github('langflow-ai/langflow', '504c02fc47e76087b82b0e7cbe4186e9cdd916d4')],
    demoEdit: replaceOnce('src/backend/base/langflow/api/v1/users.py', 'async def add_user(\n', 'async def add_user(  # demo edit\n'),
  },
};

const id = (...names) => names.map((n) => `[data-testid="${n}"]`);
// WINDOW is the app without its sidebar.
const WINDOW = ['main'];
const DETAIL = id('endpoint-detail');
const API = id('summary-strip', 'endpoints-footer', 'endpoint-detail');
const ENTRY = [...id('entry-footer', 'entry-detail'), '#main h1, main h1'];
const MAP = id('arch-section');
const SCHEMA = id('source-cards', 'table-detail', 'table-list');
const PEEK = [...DETAIL, '[data-testid="split-bottom"]'];
const OPERATION = ['li:has([data-testid="operation-detail"])'];
const enc = encodeURIComponent;

const tab = async (v, route, name, repository = '', extra = '') => v.open(`#/api?sel=${enc(await v.route(route, repository))}&tab=${name}${extra}`, repository ? `?repository=${repository}` : '');
// operation opens one operation of the Explorer at the top of the page.
const operation = async (v, route, repository = '') => {
  await v.open(`#/explorer?route=${enc(await v.route(route, repository))}`, repository ? `?repository=${repository}` : '');
  await v.top(v.page.locator(OPERATION[0]));
};

// help opens the question about LANGFLOW_URL on the page Couldn't read.
const help = async (v) => {
  await v.open('#/unread');
  await v.click(v.id('unread-cause').filter({ hasText: 'client calls' }));
  const q = v.id('help-question').filter({ hasText: 'LANGFLOW_URL' }).first();
  await v.click(q.getByTestId('help-answer'));
  await v.top(q, 0);
};

// The cause's head and the open question under it, without the next questions.
const QUESTION = async (v) => {
  const pane = await v.id('unread-detail').boundingBox(), q = await v.id('help-question').filter({ hasText: 'LANGFLOW_URL' }).first().boundingBox();
  const [x, y] = [pane.x - 6, pane.y - 6];
  return { x: Math.round(x * 2), y: Math.round(y * 2), w: Math.round((pane.width + 12) * 2), h: Math.round((q.y + q.height - y) * 2) };
};

const API_PAGE = '/features/apis-and-callers/';
const ARCHITECTURE_PAGE = '/features/architecture-and-flows/';
const CHANGES_PAGE = '/features/change-impact/';
const SCHEMA_PAGE = '/features/schema-and-data/';
const FIRST_PAGE = '/features/first-look/';
const SECURITY_PAGE = '/features/security-review/';
const MCP_PAGE = '/features/mcp-server/';

const scenes = [
  {
    name: 'overview-owncast', repository: 'owncast', crop: id('overview-page'),
    take: (v) => v.open('#/overview'),
    expect: ['273', '326', '127', '165', 'web → owncast', 'aren\'t listed', 'goose', 'Security:'],
    caption: "Start from one page: the parts, the interfaces, and what it couldn't read.",
    alt: 'The Overview page of Graphvein on owncast: its parts, the web app web and the server owncast with 127 HTTP calls between them, and the numbers of external systems and tooling; its interfaces, 273 routes and 326 client calls of which 127 are linked; the migrations of goose, which are found and not read; one line on what to look at first in Security; and what Graphvein could not read, one line for each cause.',
    shown: 'Overview of owncast: Parts, Interfaces, Data, What Graphvein could not read, Start here.',
  },
  {
    name: 'api-owncast-callers', repository: 'owncast', crop: API,
    take: (v) => tab(v, 'GET /api/config', 'callers'),
    expect: ['38% linked of 326 client calls', '127 linked', '14 dynamic', '19 wrapper', '15 ambiguous', '165 no linked caller in production', 'Both callers rest on 1 assumption', 'ClientConfigService.getConfig'],
    caption: "On a messy repository, every call it couldn't link is counted by reason.",
    alt: "The API section on owncast: of 326 client calls, 127 linked, 14 dynamic, 19 behind a wrapper and 15 ambiguous, and 165 routes with no linked caller in production; the route GET /api/config has two linked callers, and the one assumption both rest on is a line above them.",
    shown: 'owncast, API: the summary strip, the endpoint list, GET /api/config with its Callers tab.',
  },
  {
    name: 'flow-axum-downstream', repository: 'conduit', crop: DETAIL, margin: 4,
    take: async (v) => { await tab(v, 'POST /api/articles/{slug}/favorite', 'flow', 'axum', '&hops=1'); await v.click(v.page.getByRole('button', { name: /Handler \+ downstream/ })); },
    expect: ['favorite_article', 'article_by_id', 'article_favorite', 'Reads and writes · 1.0', 'No stored callers'],
    caption: 'From handler to the tables it reads and writes, one hop at a time.',
    alt: 'The Flow tab of POST /api/articles/{slug}/favorite in a Rust axum backend: the handler favorite_article calls article_by_id, which reads the tables article, user and follow; article_favorite is read and written, each edge labelled 1.0; a note says the route has no stored callers in this repository.',
    shown: 'Project conduit-rust, member axum: Flow at 1 hop, handler and downstream.',
  },
  {
    name: 'architecture-axum-link', repository: 'conduit', crop: MAP,
    take: (v) => v.open(`#/architecture?edge=${enc('http:react:.->axum:.')}`),
    expect: ['27 HTTP calls', 'TLS', 'Not known', 'sqlx schema', 'Inferred'],
    caption: "A link and what it rests on: its count, the middleware before the routes, and what is not known.",
    alt: "The Architecture map of a project in three layers: the web app react, the Axum server and its database. The link from react to axum is selected; its panel lists 27 HTTP calls, the middleware that runs before the routes, TLS as not known, the inferred number 0.7 with its reason, and the calls with their lines.",
    shown: 'Architecture of project conduit-rust, All, the HTTP link from react to axum selected.',
  },
  {
    name: 'architecture-conduit-all', repository: 'conduit', page: ARCHITECTURE_PAGE, section: 'Several repositories on one map', crop: MAP,
    take: (v) => v.open('#/architecture'),
    expect: ['react', 'Web app', 'axum', '19 routes', 'sqlx schema', '5 tables', 'Inferred roles 2'],
    caption: 'Two repositories on one map: the web app of one, the server and the database of the other.',
    alt: 'The Architecture map of a project under All, in three layers: Apps with react, a web app with 28 client calls; Backend with axum and its 19 routes; Databases with the sqlx schema and its 5 tables. 27 HTTP calls lead from react to axum and 49 uses from axum to the database. A mark at a layer says that the roles in it are inferred.',
    shown: 'Architecture of project conduit-rust, All.',
  },
  {
    name: 'schema-axum-article', repository: 'conduit', crop: id('table-detail'), margin: 4,
    take: (v) => v.open('#/schema', '?repository=axum'),
    expect: ['article', 'Complete', 'Precise', 'primary key (article_id)', 'on delete cascade'],
    caption: 'Tables, keys and cascades, read straight from the migrations.',
    alt: 'The Schema section on a sqlx migration set: the table article, Complete and Precise, with its primary and unique keys, related tables, and typed columns with their keys and an on-delete-cascade foreign key to user.',
    shown: 'Schema of axum: the table article.',
  },
  {
    name: 'schema-axum-assumptions', repository: 'conduit', crop: id('assumptions-tab', 'source-cards'),
    take: (v) => v.open('#/schema?tab=assumptions', '?repository=axum'),
    expect: ['What the migrations use', 'Rows that rest on it (91)', 'nothing else changed the tables', 'Table list may be incomplete'],
    caption: 'Every assumption a table rests on, written out, with how many facts depend on it.',
    alt: "The Schema section's Assumptions tab on a sqlx migration set: each assumption the schema facts rest on, such as that every migration ran without an error, in order, and nothing else changed the tables, with how many facts rest on it, and the warning that the table list may be incomplete.",
    shown: 'Schema of axum, Assumptions tab.',
  },
  {
    name: 'explorer-axum-try-it', repository: 'conduit', crop: OPERATION,
    take: async (v) => { await operation(v, 'PUT /api/user', 'axum'); await v.click(v.id('operation-detail').getByRole('button', { name: 'Try it out' })); await v.top(v.page.locator(OPERATION[0])); },
    expect: ['/api/user', 'update_user', 'Try it out', 'No environment is configured', 'Request body'],
    caption: 'Try it out, guarded: no environment, no request.',
    alt: 'The Explorer on an axum backend: PUT /api/user with its handler update_user as a fact, the Try it out panel open with no environment configured, so nothing is sent, and below it the sections for headers, request body and responses.',
    shown: 'Explorer of axum: PUT /api/user with Try it out open.',
  },
  {
    name: 'project-axum-cross-repo-callers', repository: 'conduit', crop: DETAIL, margin: 4,
    take: (v) => tab(v, 'POST /api/articles/{slug}/favorite', 'callers', 'axum'),
    expect: ['No caller inside axum; 3 calls of other repositories', 'All 3 links rest on 1 assumption', 'Inferred · 0.7', 'articleFavoriteToggleAction'],
    caption: 'Callers from another repository, with the assumption they rest on.',
    alt: 'A project of two repositories: the Rust route POST /api/articles/{slug}/favorite has no caller inside its own repository and three callers in the React repository, all inferred 0.7 and resting on one assumption, which is one line above them.',
    shown: 'Project conduit-rust, member axum: callers in other repositories.',
  },
  {
    name: 'project-conduit-view', repository: 'conduit', crop: id('project-view'),
    take: (v) => v.open('#/project'),
    expect: ['46 cross-repository links', 'No consumes declarations', 'left no source ambiguous'],
    caption: 'A project of two repositories: its members, their links, and what they rest on.',
    alt: 'The Project view of a project of two repositories: its members with their checkouts and freshness, 46 cross-repository links, each inferred with its assumption, no consumes declarations, and no ambiguous call left.',
    shown: 'Project view of conduit-rust.',
  },
  {
    name: 'cli-gh-tree', repository: 'gh', crop: WINDOW,
    take: (v) => v.open('#/api?transport=cli'),
    expect: ['109 commands', '146 commands in', 'handler function not confirmed', 'accessibility'],
    caption: 'gh: 109 commands as one tree, and 146 more that were found but not read. No handler is claimed, since none is proven.',
    alt: 'The CLI tab of Graphvein on the GitHub CLI: the program gh and 109 of its Cobra commands as a tree, with a line that says 146 more commands in 136 files were found but not read; each command is marked as registered only on some code paths and with its handler not confirmed, explained once in the legend.',
    shown: 'gh, API, CLI tab: the command tree.',
  },
  {
    name: 'mcp-slack-shares', repository: 'slack', crop: ENTRY,
    take: async (v) => { await v.open('#/api?transport=mcp'); await v.click(v.id('entry-row').filter({ hasText: 'conversations_history' })); await v.click('shares-line'); },
    expect: ['22 MCP tools', 'middleware passes calls', 'checked on 170 claims', 'Shares code with', 'attachment_get_data'],
    caption: 'slack-mcp-server: a Go MCP tool, its handler under one stated assumption, and the tools it shares code with.',
    alt: 'The MCP tools tab on slack-mcp-server: the tool conversations_history, its handler method named under one assumption about middleware, and the other tools whose handlers reach the same function.',
    shown: 'slack-mcp-server, API, MCP tools tab: conversations_history.',
  },
  {
    name: 'mcp-kaneo-inferred', repository: 'kaneo', crop: ENTRY,
    take: async (v) => { await v.open('#/api?transport=mcp&sub=inferred'); await v.click(v.id('entry-row').filter({ hasText: /^create_task$/ })); },
    expect: ['42 inferred', 'startup checks pass', 'build and loading change nothing', 'checked on 75 claims'],
    caption: 'kaneo: TypeScript MCP tools are all inferred, each with the assumptions it rests on.',
    alt: 'The MCP tools tab on kaneo: 42 TypeScript MCP tools, all inferred; the tool create_task holds only if its startup checks pass and the build changes nothing, and each assumption is written out.',
    shown: 'kaneo, API, MCP tools tab, Inferred: create_task.',
  },
  {
    name: 'architecture-umami-mcp', repository: 'umami', crop: MAP,
    take: (v) => v.open(`#/architecture?node=${enc('c:packages/mcp')}`),
    expect: ['23 tools', 'umami', 'Prisma schema', 'api-client'],
    caption: 'umami: the MCP server of the repository, selected, with its 23 tools and what it is linked to.',
    alt: 'The Architecture map of umami in layers: the web app umami, the package api-client, the databases, an external system, and the program mcp, which is selected. Its panel lists its links step by step, its 23 tools in 38 files, and its role, CLI.',
    shown: 'Architecture of umami, the program mcp selected.',
  },
  {
    name: 'schema-umami-prisma', repository: 'umami', crop: SCHEMA,
    take: async (v) => { await v.open('#/schema'); await v.click(v.page.locator('[data-testid="table-row"]').filter({ hasText: /^website\s*schema/ })); },
    expect: ['26 tables', 'Prisma migrations found, not read yet', 'primary key (website_id)', 'All 26 tables complete'],
    caption: 'umami: tables read from a Prisma schema, each resting on stated assumptions; its migrations are found, not read.',
    alt: 'The Schema section on umami: the Prisma model file read as 26 complete tables, the Prisma migrations listed as found but not read, and the table website with its typed columns, keys and the assumptions its facts rest on.',
    shown: 'Schema of umami: the table website.',
  },
  {
    name: 'api-memos-all', repository: 'memos', crop: WINDOW,
    take: (v) => v.open('#/api?transport=all'),
    expect: ['10 routes', '7 commands', 'callers not modelled'],
    caption: 'memos: HTTP routes and CLI commands in one list.',
    alt: 'The API section on memos: its HTTP routes and its CLI commands in one list; the commands say that callers are not modelled.',
    shown: 'memos, API, All tab.',
  },
  // ollama stands ready for gh and memos (`spare`): v0.4.2 had lost the
  // commands of both.
  {
    name: 'cli-ollama-tree', repository: 'ollama', spare: true, crop: ENTRY,
    take: async (v) => { await v.open('#/api?transport=cli'); await v.click(v.id('entry-row').filter({ hasText: /^create/ })); },
    expect: ['program ollama with 18 commands', 'Cobra', 'handler function not confirmed', 'create', 'pull'],
    caption: 'ollama: its Cobra commands as one tree. Their handlers are not proven, so none is claimed.',
    alt: 'The CLI tab of Graphvein on ollama: the program ollama and its 18 Cobra commands as a tree, each marked as registered only on some code paths and with its handler not confirmed, explained once in the legend; the command create is selected.',
    shown: 'ollama, API, CLI tab: the command tree, create selected.',
  },
  {
    name: 'api-ollama-all', repository: 'ollama', spare: true, crop: id('summary-strip', 'endpoints-footer', 'entry-detail'),
    take: async (v) => { await v.open('#/api?transport=all'); await v.page.getByLabel('Filter routes, procedures and commands').fill('create'); await v.settle(300); await v.click(v.id('all-entry-row')); },
    expect: ['79 routes', '/api/create', 'ollama create', '1 of 19 commands', 'callers not modelled'],
    caption: 'ollama: HTTP routes and CLI commands in one list.',
    alt: 'The API section on ollama with the filter "create": the HTTP route POST /api/create and the CLI command ollama create in one list; the group of commands says that callers are not modelled, and the selected command shows its cobra framework and the assumption its details rest on.',
    shown: 'ollama, API, All tab, filtered by "create".',
  },
  {
    name: 'cli-crates-io-rust', repository: 'crates', crop: ENTRY,
    take: async (v) => { await v.open('#/api?transport=cli&sub=inferred'); await v.click(v.id('entry-row').filter({ hasText: 'crates_io_smoke_test' })); },
    expect: ['Checked on real code', '1 command', 'Limited evidence', '41 commands', 'checked on 31 claims'],
    caption: 'crates.io: Rust clap commands, grouped by the assumption they rest on and the evidence behind it.',
    alt: 'The CLI tab on crates.io: its Rust clap commands, grouped by the assumption they rest on and how much real code that kind of claim was checked against: one command checked, 41 with limited evidence. The checked one, crates_io_smoke_test, is selected with its two assumptions written out.',
    shown: 'crates.io, API, CLI tab, Inferred: crates_io_smoke_test.',
  },
  {
    name: 'architecture-robot-shop-services', repository: 'robotshop', crop: MAP,
    take: (v) => v.open('#/architecture'),
    expect: ['catalogue', 'paypal.com', 'shipping', 'web', 'rabbitmq', 'Declared dependency'],
    caption: "robot-shop in layers: the web page, seven services, their databases and queues, and a public API.",
    alt: "The Architecture map of robot-shop in layers: the web page at the top with HTTP calls to the services shipping, cart, catalogue and user; payment calls cart and user, and cart calls catalogue; below them the databases and queues that the Compose files start, with dotted lines for declared dependencies; paypal.com as an external system; and the tooling.",
    shown: 'Architecture of robot-shop, nothing selected.',
  },
  {
    name: 'api-robot-shop-service-call', repository: 'robotshop', crop: PEEK, margin: 4,
    take: async (v) => { await tab(v, 'GET /product/{sku}', 'callers'); await v.click('peek-button'); },
    expect: ['getProduct', 'cart/server.js:362', 'Exact path match · 0.3', 'catalogueHost'],
    caption: "robot-shop: the cart service's request to the catalogue service, linked to its route.",
    alt: "The API section on robot-shop: the catalogue service's route GET /product/{sku} with two callers, one in the cart service and one in the web page; the cart service's request to 'http://' + catalogueHost + ':8080/product/' + sku is labelled 'Exact path match · 0.3', with the code shown.",
    shown: 'robot-shop, API: GET /product/{sku}, the call in cart/server.js open.',
  },
  {
    name: 'api-robot-shop-services', repository: 'robotshop', page: API_PAGE, section: 'Routes of several services',
    crop: id('service-filter-box', 'endpoints-footer', 'endpoint-detail'),
    take: (v) => tab(v, 'GET /cart/{id}', 'callers'),
    expect: ['Service', '31 routes', 'Express, Spring', '84% linked of 25 client calls', 'shipping', 'catalogue'],
    caption: 'robot-shop: each route with its service, and a filter for one of them.',
    alt: 'The API section on robot-shop, a repository of several services: 31 Express and Spring routes, each with the service it belongs to, among them GET /health of four services, and a Service filter above the list.',
    shown: 'robot-shop, API: the service filter and the service of each route.',
  },
  {
    name: 'api-robot-shop-spring', repository: 'robotshop', page: API_PAGE, section: 'Java: annotated Spring MVC controllers', crop: PEEK, margin: 4,
    take: async (v) => { await tab(v, 'POST /confirm/{id}', 'callers'); await v.click('peek-button'); },
    expect: ['/confirm/{id}', 'Spring', 'Fact · 1.0', 'web/static/js/controller.js:352', 'Exact path match · 0.3', '/api/shipping/confirm/'],
    caption: "robot-shop: a Spring route, and the AngularJS call that reaches it through nginx.",
    alt: "The Spring route POST /confirm/{id} of robot-shop's shipping service, a fact, with one caller: an AngularJS $http call to /api/shipping/confirm/ in the web page, linked through nginx and labelled 'Exact path match · 0.3', with the code shown.",
    shown: 'robot-shop, API: POST /confirm/{id}, its caller in controller.js open.',
  },
  {
    name: 'api-robot-shop-no-caller', repository: 'robotshop', page: API_PAGE, section: 'A route without a linked caller', crop: DETAIL, margin: 4,
    take: async (v) => { await tab(v, 'GET /users', 'callers'); await v.page.getByText('Show what could not be followed').click(); await v.settle(200); },
    expect: ['No linked caller in production', 'Java or Kotlin and PHP HTTP clients, which Graphvein does not read', 'CatalogueService.php'],
    caption: 'robot-shop: no linked caller, and the client code that was not read.',
    alt: 'The route GET /users of robot-shop without a linked caller: Graphvein names a Java and a PHP HTTP client in the repository that it does not read and that may call the route, each with its file.',
    shown: 'robot-shop, API: GET /users, what could not be followed is open.',
  },
  {
    name: 'explorer-robot-shop-name-service', repository: 'robotshopUnnamed', demo: true, page: ARCHITECTURE_PAGE, section: 'A service that no deployment file names',
    crop: async (v) => {
      const part = await v.page.locator('[data-testid="service-part"][data-service="folder:user"]').boundingBox(), save = await v.id('name-save').boundingBox();
      const [x, y] = [part.x - 6, part.y - 6];
      return { x: Math.round(x * 2), y: Math.round(y * 2), w: Math.round((part.width + 12) * 2), h: Math.round((save.y + save.height + 20 - y) * 2) };
    },
    take: async (v) => {
      const part = v.page.locator('[data-testid="service-part"][data-service="folder:user"]');
      await v.open('#/explorer');
      await v.click(part.getByTestId('name-link'));
      await v.click(v.id('name-preset'));
      await v.click('link-toggle');
      await v.click(v.id('address-preset').first().getByRole('checkbox'));
      await v.click('name-preview');
      await v.id('link-effect').waitFor();
      await v.top(part);
    },
    expect: ['8 routes move to user', '6 calls link to user, as you declared', 'payment/payment.py:64', 'user:8080', 'Save to graphvein.yaml'],
    caption: 'robot-shop in a demo without its user service in Compose: the calls an address would link, before anything is written.',
    alt: 'The Explorer on a demo copy of robot-shop whose Compose file does not name the user service: after naming the folder user and picking the address user:8080, a preview says that 8 routes move and lists the 6 calls that would be linked, with the change to graphvein.yaml.',
    shown: 'robot-shop with the service user taken out of docker-compose.yaml: Name this service, preview.',
  },
  {
    name: 'api-openwebui-callers', repository: 'openwebui', crop: API,
    take: (v) => tab(v, 'GET /api/v1/prompts/list', 'callers'),
    expect: ['of 704 client calls', '559 linked', 'getPromptItems', 'getPromptList', 'Exact path match · 0.9'],
    caption: "Open WebUI: the Svelte app's API helpers, linked to their FastAPI routes.",
    alt: "The API section on Open WebUI: 559 of 704 client calls linked; the FastAPI route GET /api/v1/prompts/list has two callers in the Svelte app's src/lib/apis, labelled 'Exact path match · 0.9'.",
    shown: 'Open WebUI, API: GET /api/v1/prompts/list with its callers.',
  },
  {
    name: 'explorer-fastapi-operation', repository: 'fastapi', page: API_PAGE, section: 'API docs, with a guarded Try it out', crop: OPERATION,
    take: (v) => operation(v, 'PATCH /api/v1/users/{user_id}'),
    expect: ['/api/v1/users/{user_id}', 'update_user', 'Request body', 'UserUpdate', 'Responses', 'UserPublic', 'OAuth2PasswordBearer', "Graphvein didn't read the bodies of 400, 403, 404 and 409"],
    caption: 'The full-stack FastAPI template: what a route accepts and answers, with the line each item was read on.',
    alt: "The Explorer on the full-stack FastAPI template: PATCH /api/v1/users/{user_id} with its handler update_user, the path parameter, the Authorization header, the five fields of the request body, the responses 200, 400, 403, 404, 409 and 422, and the security scheme, each with its file and line; a line says that the bodies of 400, 403, 404 and 409 were not read.",
    shown: 'Explorer of the FastAPI template: PATCH /api/v1/users/{user_id} at rest.',
  },
  {
    name: 'explorer-seerr-middleware', repository: 'seerr', page: API_PAGE, section: 'API docs, with a guarded Try it out', crop: OPERATION,
    take: async (v) => {
      await operation(v, 'PUT /api/v1/overrideRule/{ruleId}');
      for (const b of await v.page.getByRole('button', { name: /^(From middleware|Headers)/ }).all()) if (await b.getAttribute('aria-expanded') === 'false') await b.click();
      await v.settle(200);
    },
    expect: ['From middleware', 'isAuthenticated()', '403', 'checkUser'],
    caption: 'seerr: what middleware reads and answers before the handler, listed apart.',
    alt: "The Explorer on seerr: PUT /api/v1/overrideRule/{ruleId} with its path parameters, the names the handler reads from the request body and its responses; listed apart under From middleware, checkUser reads the headers X-API-Key and X-API-User, and isAuthenticated() answers 403, each with its file and line.",
    shown: 'Explorer of seerr: PUT /api/v1/overrideRule/{ruleId}, the items from middleware open.',
  },
  {
    name: 'schema-fastapi-alembic', repository: 'fastapi', page: SCHEMA_PAGE, section: 'Alembic migrations, without running them', crop: SCHEMA,
    take: async (v) => { await v.open('#/schema'); await v.click(v.page.locator('[data-testid="table-row"]').filter({ hasText: /^user/ })); },
    expect: ['5 migrations', 'alembic', 'Partial · 1 reason', '1 of 2 tables complete'],
    caption: 'The full-stack FastAPI template: two tables from its Alembic revisions, one of them partial, with the reason.',
    alt: 'The Schema section on the full-stack FastAPI template: an Alembic set of 5 revisions with the tables user and item; user is complete, with its columns and the types as written in the revisions, and item is marked partial with one reason; the SQLModel tables of the same names are listed beside them.',
    shown: 'Schema of the FastAPI template: the Alembic set, the table user.',
  },
  {
    name: 'changes-fastapi-impact', repository: 'fastapiEdit', demo: true, crop: id('item-pane'),
    take: async (v) => { await v.open('#/changes?tab=impact&depth=5'); await v.click(v.page.getByRole('tab', { name: 'Impact' })); },
    expect: ['create_item', 'This change reaches 5 places within 5 steps', 'Fact · 1.0', 'AddItem', 'Items', 'Inferred · 0.8'],
    caption: 'A demo one-line edit to a FastAPI handler, and the frontend code it may reach.',
    alt: 'The Changes section on the full-stack FastAPI template after a demo one-line edit to the create_item handler: its route as a fact, then the generated client call, the client method and the React components that may be affected, each inferred 0.8.',
    shown: 'Changes, DEMO EDIT (one line added to create_item in a copy, not an upstream change): Impact at depth 5.',
  },
  {
    name: 'changes-miniflux-impact', repository: 'minifluxEdit', demo: true, page: CHANGES_PAGE, section: 'Callers of Go methods', crop: id('item-pane'),
    take: async (v) => { await v.open('#/changes?tab=impact&depth=2'); await v.click(v.page.getByRole('tab', { name: 'Impact' })); },
    expect: ['Storage.RemoveFeed', 'within 2 steps', 'handler.removeFeedHandler', 'DELETE /v1/feeds/{feedID}', 'Fact · 1.0'],
    caption: 'miniflux: a demo edit to a Go method, the handlers that call it, and their routes.',
    alt: 'The Changes section on miniflux after a demo one-line edit to the method Storage.RemoveFeed: five functions that call it, directly or in two steps, two places that hand one of them on as a callback, and three routes whose handlers call it, among them DELETE /v1/feeds/{feedID}. The functions and routes are facts with their file and line; the callbacks are inferred.',
    shown: 'Changes, DEMO EDIT (a comment added to Storage.RemoveFeed in a copy, not an upstream change): Impact at depth 2.',
  },
  // The section Security, the login checks and the export.
  {
    name: 'security-fastapi-first', repository: 'fastapi', page: SECURITY_PAGE, section: 'What to look at first', crop: ['main h1', ...id('security-dashboard')],
    take: (v) => v.open('#/security'),
    expect: ['What to look at first', '4 routes write to a table', '23 routes', '17', '6', 'compose.override.yml publishes the database db on port 5432', '3 texts to replace'],
    caption: 'The full-stack FastAPI template: routes that write without a login check seen, and the published database, first.',
    alt: 'The section Security on the full-stack FastAPI template. What to look at first: 4 routes that write to a table and have no login check seen, the database that compose.override.yml publishes on port 5432, and 3 texts to replace in .env. Beside it the counts: of 23 routes, a login check was seen on 17 and none on 6; 3 passwords and tokens, 10 published ports.',
    shown: 'Security of the FastAPI template: the dashboard at rest.',
  },
  {
    name: 'api-seerr-login', repository: 'seerr', page: SECURITY_PAGE, section: 'Which routes check a login', crop: API,
    take: async (v) => { await tab(v, 'POST /api/v1/request/{requestId}/retry', 'overview'); await v.click('login-line'); },
    expect: ['Login check seen', '194 seen', '23 not known', '2 checks, one after the other', 'Both checks work only if settings.main.apiKey is not empty.', 'server/routes/index.ts:159', 'All routes under /api/v1/request', 'server/routes/request.ts:754', 'Only this route · also asks for Permission.MANAGE_REQUESTS', 'Answers 403'],
    caption: 'seerr: a route with two login checks, one for all routes under /api/v1/request and one for this route only, and the setting both rest on.',
    alt: 'The API section on seerr: every route has an icon for its login check, 194 seen and 23 not known. The route POST /api/v1/request/{requestId}/retry is open with its two login checks, one after the other: isAuthenticated() at server/routes/index.ts:159 stands for all routes under /api/v1/request, and isAuthenticated(Permission.MANAGE_REQUESTS) at server/routes/request.ts:754 stands for this route only and also asks for that permission. Both answer 403 without a login and work only if settings.main.apiKey is not empty.',
    shown: 'seerr, API: a route with its two login checks open.',
  },
  {
    name: 'security-seerr-outside', repository: 'seerr', page: SECURITY_PAGE, section: 'Passwords, ports and outside systems', crop: WINDOW,
    take: (v) => v.open('#/security?view=outside'),
    expect: ['Outside systems 12', 'api.themoviedb.org', 'Encrypted (https)', 'server/lib/notifications/agents/pushover.ts:225', 'Address not known 22'],
    caption: 'seerr: the hosts outside the project that the code calls, with the places, and the calls whose address is not known.',
    alt: 'Outside systems in the section Security on seerr: 12 hosts that the code calls, such as api.themoviedb.org and plex.tv, each with its encryption and the file and line of the call; 4 of them rest on one assumption, stated once above the table; 22 calls have an address that is not known.',
    shown: 'Security of seerr, Outside systems at rest.',
  },
  {
    name: 'security-fastapi-code', repository: 'fastapi', page: SECURITY_PAGE, section: 'Passwords, ports and outside systems', crop: WINDOW,
    take: async (v) => { await v.open('#/security?view=passwords'); await v.click(v.id('security-row').filter({ hasText: 'SECRET_KEY' })); },
    expect: ['SECRET_KEY', 'Texts to replace 3', 'Graphvein hides passwords and tokens', 'FIRST_SUPERUSER_PASSWORD=**********', 'SMTP_HOST=localhost'],
    caption: 'FastAPI template: the lines around a password, with stars in place of the value.',
    alt: 'The table Passwords and tokens of Security on the full-stack FastAPI template, with three texts to replace in the file .env. The row SECRET_KEY is chosen and shows the lines around it: the names and the other settings can be read, and stars stand in place of SECRET_KEY and FIRST_SUPERUSER_PASSWORD.',
    shown: 'Security of the FastAPI template, Passwords and tokens, the row SECRET_KEY open.',
  },
  {
    name: 'export-fastapi-dialog', repository: 'fastapi', page: SECURITY_PAGE, section: 'Tables for people without Graphvein', crop: ['dialog[open]'], margin: 0,
    take: async (v) => { await v.open('#/security'); await v.click('export-open'); },
    expect: ['Excel', 'CSV', 'JSON', 'Login checks 23', 'get_current_user', 'The first 7 of 23 rows', 'does not contain their values'],
    caption: 'The full-stack FastAPI template: the first rows of a table before it is saved.',
    alt: 'The dialog Export the security overview on the full-stack FastAPI template: Excel, CSV or JSON, one tab for each sheet, and the first 7 of 23 rows of Login checks, with the check get_current_user, its file and line and the answer 401; a line says that the file lists where 3 passwords and tokens stand and does not contain their values.',
    shown: 'Security of the FastAPI template, the export dialog as it opens.',
  },
  {
    name: 'overview-agent', repository: 'fastapiPage', page: FIRST_PAGE, section: 'An overview in words, written by your agent', crop: WINDOW,
    take: async (v) => { await v.open('#/overview?view=agent'); await v.click(v.page.getByRole('button', { name: /^\d references? for: For password recovery/ })); },
    expect: ['Written by Codex', 'What it does', 'Main flows', 'For password recovery', '2 references', 'recover_password', 'reads user', 'generate_password_reset_token'],
    caption: 'The full-stack FastAPI template: an overview written by a coding agent; the number after a statement opens the code it rests on.',
    alt: 'The Overview of the full-stack FastAPI template, tab Written by your agent: short statements under What it does, Parts and Main flows, each with the number of its references. The statement about password recovery is open; beside it stand its two references, the route POST /api/v1/password-recovery/{email} and the function recover_password, and the code in backend/app/api/routes/login.py from line 53.',
    shown: 'Overview of the FastAPI template, Written by your agent: the references of the statement about password recovery.',
  },
  {
    name: 'decisions-ris', repository: 'ris', page: FIRST_PAGE, section: 'Why it is built this way', crop: WINDOW,
    take: async (v) => { await v.open('#/decisions?status=replaced'); await v.click(v.id('decision-row').filter({ hasText: /0003/ })); },
    expect: ['All 25', 'Accepted 21', 'Proposed 2', 'Replaced 2', 'Use Spring WebFlux reactive stack', 'Replaced by 0016 Identify Reactive WebFlux as Technical Debt in Caselaw'],
    caption: 'ris-backend-service: a record that was superseded, and the one that replaced it.',
    alt: 'The section Decisions on ris-backend-service: 25 records, 21 accepted, 2 proposed and 2 replaced. The filter shows the replaced ones, and record 0003, Use Spring WebFlux reactive stack, is open with its text and a link to the record that replaced it, 0016.',
    shown: 'Decisions of ris-backend-service, filter Replaced, record 0003 open.',
  },
  {
    name: 'api-dokploy-procedure', repository: 'dokploy', page: API_PAGE, section: 'tRPC and Effect RPC procedures', crop: API,
    take: (v) => v.open(`#/api?transport=rpc&sel=${enc('rpc_procedure:apps/dokploy/server/api/routers/application.ts#applicationRouter.PROCEDURE%20deploy')}&tab=callers`),
    expect: ['652 procedures', '1,415 linked', 'application.deploy', 'mutation', '3 callers', 'ShowGeneralApplication', 'Inferred · 0.6', '643 seen', '9 not known'],
    caption: 'dokploy: a tRPC procedure, and the components that call it. Calls in tests are left out.',
    alt: 'The API section on dokploy, tab Procedures: 652 tRPC procedures and, tests left out, 1,415 calls linked to them, each procedure with its callers and the icon of its login check. The mutation application.deploy is open with its three callers, the components ShowGeneralApplication, ShowOverviewServices and EnvironmentPage, each inferred at 0.6 and resting on one assumption.',
    shown: 'dokploy, API, Procedures: application.deploy with its Callers tab, tests left out.',
  },
  {
    name: 'api-cap-effect', repository: 'cap', page: API_PAGE, section: 'Programs written with Effect', crop: API,
    take: (v) => v.open(`#/api?transport=http&sel=${enc('route:apps/web/app/api/developer/console/upload/%5B...route%5D/route.ts#POST%20%2Fapi%2Fdeveloper%2Fconsole%2Fupload%2Fcreate')}&tab=callers`),
    expect: ['338 routes', 'Effect', '/api/developer/console/upload/create', '1 caller'],
    caption: 'Cap: a route served by an Effect HttpApi, and the call that reaches it.',
    alt: 'The API section on Cap: 338 HTTP routes of Effect and Next.js. The Effect route POST /api/developer/console/upload/create is open on its Callers tab, with the one call that reaches it, its file and line, and the label that says how it was matched.',
    shown: 'Cap, API, HTTP: POST /api/developer/console/upload/create with its Callers tab.',
  },
  {
    name: 'api-upscayl-electron', repository: 'upscayl', page: API_PAGE, section: 'Electron: from a window to the main process', crop: API,
    take: (v) => v.open(`#/api?transport=tauri_ipc&sel=${enc('ipc_command:electron/index.ts#HANDLE%20Select%20a%20Folder')}&tab=callers`),
    expect: ['26 channels', '49 linked', 'Select a Folder', '2 linked', 'Inferred · 0.6', 'UpscaylSteps.outputHandler', 'Home.selectFolderHandler', 'ipcMain.handle'],
    caption: 'upscayl: a channel that the main process handles, and the two places in the page that call it.',
    alt: 'The API section on upscayl, tab Electron IPC: 26 channels, and 49 of 52 messages linked to them. The channel Select a Folder is open, a fact from ipcMain.handle, with its two callers in the page, UpscaylSteps.outputHandler and Home.selectFolderHandler, each inferred at 0.6 and resting on one assumption.',
    shown: 'upscayl, API, Electron IPC: Select a Folder with its Callers tab.',
  },
  {
    name: 'schema-wacrm-function', repository: 'wacrm', page: SCHEMA_PAGE, section: 'Supabase functions and storage', crop: id('object-detail'), margin: 4,
    take: async (v) => { await v.open('#/schema'); await v.click(v.id('object-group-header').filter({ hasText: 'Functions' })); await v.click(v.id('object-row').filter({ hasText: 'dashboard_overview' })); },
    expect: ['Database function', 'dashboard_overview', '068_deals_same_account_pipeline.sql:32', 'Called by', 'loadOverview', 'overview.ts:181'],
    caption: 'wacrm: a SQL function of the migrations and the code that calls it.',
    alt: "The SQL function dashboard_overview in the Schema section on wacrm: the migration and line of its current body, its arguments, what it returns and that it runs with its owner's rights; it is called by loadOverview in overview.ts:181, which rests on two named assumptions, and one more call may use it.",
    shown: 'Schema of wacrm, Functions: dashboard_overview.',
  },
  {
    name: 'jump-seerr-text', repository: 'seerr', page: MCP_PAGE, section: 'Search the text', crop: id('jump-to'), margin: 0,
    take: async (v) => {
      await v.open('#/api');
      await v.click('jump-to-button');
      await v.click(v.id('jump-sides').getByRole('button').nth(1));
      await v.id('jump-input').fill('isAuthenticated(Permission.MANAGE_REQUESTS');
      await v.page.keyboard.press('Enter');
      await v.id('text-row').first().waitFor();
      await v.settle(500);
    },
    expect: ['isAuthenticated(Permission.MANAGE_REQUESTS', 'Text in files', 'Production code', 'server/routes/media.ts', '/api/v1/media/{id}/{status}', 'Text matches, not facts'],
    caption: 'seerr: the lines that hold a text, each with the function or route around it.',
    alt: 'Jump to on seerr with the side Text in files: the lines of the production code that hold isAuthenticated(Permission.MANAGE_REQUESTS, grouped by file, each with its line number and the route it stands in, such as POST /api/v1/media/{id}/{status}; a line below says that these are text matches, not facts.',
    shown: 'seerr, Jump to, Text in files: isAuthenticated(Permission.MANAGE_REQUESTS in production code.',
  },
  // The three close-ups of the home page, about 380 CSS pixels wide there.
  {
    name: 'close-parts', repository: 'robotshop', group: 0, view: { width: 520, height: 1000 }, crop: (v) => v.around('[data-testid="overview-parts"]', 6, 6, 420, 262),
    take: (v) => v.open('#/overview'),
    expect: ['Parts', 'Apps', 'web', 'Backend', 'payment', 'shipping', 'cart', 'catalogue'],
    caption: 'robot-shop: its parts, by layer.',
    alt: 'Part of the Overview of robot-shop: the parts by layer, the web page under Apps, and payment, shipping, cart, user, catalogue, dispatch and ratings under Backend.',
    shown: 'Overview of robot-shop in a narrow window, the start of Parts.',
  },
  {
    name: 'close-impact', repository: 'fastapiEdit', group: 1, demo: true, view: { width: 900, height: 900 }, crop: (v) => v.around('text=handled by the changed code', -10, -12, 436, 272),
    take: async (v) => { await v.open('#/changes?tab=impact&depth=5'); await v.click(v.page.getByRole('tab', { name: 'Impact' })); },
    expect: ['POST /api/v1/items/', 'Fact · 1.0', 'ItemsService.createItem', 'Inferred · 0.8'],
    caption: 'A demo edit of a FastAPI handler, and what it may reach.',
    alt: 'Part of Impact for a demo edit of create_item: the route POST /api/v1/items/ depends on it as a fact, and the frontend call in ItemsService.createItem may be affected, inferred at 0.8.',
    shown: 'Changes, DEMO EDIT (as changes-fastapi-impact), a narrower window: the first groups of Impact.',
  },
  {
    name: 'close-caller', repository: 'langflow', group: 2, view: { width: 600, height: 900 }, crop: (v) => v.around('text=peeking', -171, -16, 449, 280),
    take: async (v) => { await tab(v, 'POST /api/v1/users/', 'callers'); await v.click('peek-button'); },
    expect: ['Exact path match · 0.9', 'use-post-add-user.ts', 'Exact'],
    caption: 'langflow: a caller, how it was matched, and its code.',
    alt: "A caller of langflow's route POST /api/v1/users/ in use-post-add-user.ts, labelled 'Exact path match · 0.9', with its code open.",
    shown: 'langflow, API in a narrow window: POST /api/v1/users/, its caller with the code open.',
  },
  { name: 'api-callers-plain', repository: 'fastapi', readme: true, themes: ['light'], take: (v) => tab(v, 'GET /api/v1/items/', 'callers'), expect: ['ItemsService.readItems', 'Exact path match · 0.8', 'Fact · 1.0'] },
  { name: 'api-callers-technical', repository: 'fastapi', readme: true, themes: ['light'], labels: 'technical', take: (v) => tab(v, 'GET /api/v1/items/', 'callers'), expect: ['ItemsService.readItems', 'inferred 0.8 exact', 'fact 1.0'] },
  {
    name: 'architecture-langflow', repository: 'langflow', page: ARCHITECTURE_PAGE, section: 'The map in layers, and what each link rests on', crop: MAP,
    take: (v) => v.open('#/architecture'),
    expect: ['src/frontend', '180 client calls', '288 routes', '173', '609', '45 tables', 'openrouter.ai', 'Inferred roles 26'],
    caption: 'langflow in layers: the web app, its servers, 26 packages, the databases and the public APIs they call.',
    alt: 'The Architecture map of langflow in layers: the web app src/frontend with 180 client calls at the top; the servers lfx and base, which has 288 routes; the packages; the databases and queues; 19 external systems; and a command-line program. 173 HTTP calls lead from the web app to base, and 609 uses from base to a database of 45 tables.',
    shown: 'Architecture of langflow, nothing selected, the map fitted into the window.',
  },
  {
    name: 'unread-hoppscotch-causes', repository: 'hoppscotch', page: '/features/precision-and-evidence/', section: 'What it could not read, by cause', crop: id('unread-page'),
    take: (v) => v.open('#/unread'),
    expect: ["4 libraries aren't read", 'NestJS', '126 files', "397 files in Vue and Svelte aren't read", '1 folder was left out because of its name', '9 client calls have an unknown address', 'Also not read'],
    caption: 'hoppscotch: what could not be read, one row for each cause, those that matter most first.',
    alt: "What Graphvein couldn't read on hoppscotch, one row for each cause with what it means: 4 libraries without a reader, 4 places that may add routes, 397 files in Vue and Svelte, 1 folder left out because of its name, 9 client calls with an unknown address, gaps in 11 routes and 310 source files read only in part. The first cause is open: NestJS, used by 126 files, whose routes are not listed, NestJS Schedule, and two SDKs.",
    shown: "Couldn't read on hoppscotch, the first cause chosen.",
  },
  {
    name: 'unread-langflow-help', repository: 'langflow', crop: QUESTION,
    take: help,
    expect: ['60 client calls have an unknown address', 'LANGFLOW_URL', '111 calls build their URL on it', '1 Answer', 'An external service, not in this project', 'type the value'],
    caption: "Questions it can't answer alone, each with the calls that depend on it.",
    alt: "The cause '60 client calls have an unknown address' on langflow, with a question open: where the environment variable LANGFLOW_URL points when the program runs, on which 111 calls build their URL. It shows the line of code of one of these calls and the answers to choose from, an external service or a value to type.",
    shown: "Couldn't read on langflow, the cause of the client calls: the question about LANGFLOW_URL open at step 1.",
  },
  {
    name: 'unread-langflow-help-preview', repository: 'langflow', crop: QUESTION,
    take: async (v) => { await help(v); await v.click(v.id('help-preset').filter({ hasText: 'An external service' })); await v.click('help-preview'); await v.id('help-diff').waitFor(); await v.top(v.id('help-question').filter({ hasText: 'LANGFLOW_URL' }), 0); },
    expect: ['Exact preview: 111 calls external', '2 Preview', 'Confirm and write graphvein.yaml', 'unplaced'],
    caption: 'Every answer is previewed before anything is written.',
    alt: 'The preview of an answer on langflow: 111 calls marked as going to an external service, the first five of them listed from unplaced to external with file and line, and the button Confirm and write graphvein.yaml: nothing is written before.',
    shown: 'The same question after choosing An external service: step 2, Preview. Nothing is written.',
  },
  {
    name: 'changes-langflow-impact', repository: 'langflowEdit', demo: true, crop: id('item-pane'),
    take: async (v) => { await v.open('#/changes?tab=impact&depth=5'); await v.click(v.page.getByRole('tab', { name: 'Impact' })); },
    expect: ['add_user', '/api/v1/users/', 'Fact · 1.0', 'test_authz_lifecycle_contract.py', 'SignUp', 'Inferred · 0.9'],
    caption: 'A demo one-line edit, and what it may reach across the stack.',
    alt: 'Impact of a demo edit of add_user: two tests and the route POST /api/v1/users/ depend on it as facts; the SignUp page, five steps away, may be affected, inferred at 0.9.',
    shown: 'Changes, DEMO EDIT (a comment added to add_user in a copy, not an upstream change): Impact at depth 5.',
  },
  {
    name: 'mcp-langflow-python', repository: 'langflow', crop: ENTRY,
    take: async (v) => { await v.open('#/api?transport=mcp&sub=inferred'); await v.click(v.id('entry-row').filter({ hasText: 'search_templates' })); },
    expect: ['104 inferred', 'search_templates', 'no run-time rewriting', 'startup checks pass', 'build and loading change nothing', 'checked on 104 claims'],
    caption: 'langflow: Python MCP tools are inferred, each with its assumptions and the evidence behind them.',
    alt: 'The MCP tools tab on langflow: 104 Python MCP tools, all inferred; the tool search_templates holds only if three named assumptions hold, each written out, and its kind of claim was checked on 104 claims of real code.',
    shown: 'langflow, API, MCP tools tab, Inferred: search_templates.',
  },
];

// The transcripts: real output, with the fields that are left out named in
// `shown`. Values are never changed.
const pick = (o, keys) => Object.fromEntries(keys.filter((k) => o && o[k] !== undefined).map((k) => [k, o[k]]));
const indent = (o) => JSON.stringify(o, null, 2).split('\n').map((l) => `  ${l}`).join('\n');
const answer = (call, result, o) => `→ tools/call ${call.name} ${JSON.stringify(call.arguments).replace(/":/g, '": ')}\n← ${result.content[0].text}\n${indent(o)}\n`;
const nodeOf = (n) => pick(n, ['qualified_name', 'file', 'line']);
const CREATE = 'function:backend/app/api/routes/items.py#create_item';
const ENDPOINT = [{ name: 'endpoint', arguments: { target: 'GET /api/v1/items/' } }];
const IMPACT = [{ name: 'impact', arguments: { target: 'create_item' } }, { name: 'impact', arguments: { target: CREATE } }];

const transcripts = [
  {
    name: 'connect-codex', repository: 'fastapi', command: 'graphvein connect codex',
    args: ['connect', 'codex'], terminal: { answer: 'n', home: '/home/ada', folders: ['.codex'], files: { '.codex/config.toml': 'model = "gpt-5"\n' } },
    expect: ['config.toml', '[mcp_servers.graphvein]', '[y/N]'],
    shown: 'The command in a terminal, answered with n. The home folder and the places of the program and the repository are made up; everything else is unchanged.',
    caption: 'What graphvein connect shows before it changes anything.',
  },
  {
    name: 'graphvein-changes-impact-fastapi', repository: 'fastapiEdit',
    command: `graphvein changes impact '${CREATE}' --depth 5`,
    args: ['changes', 'impact', CREATE, '--depth', '5', '--repository', 'fastapi'],
    expect: ['fact confidence=1.0', 'AddItem', 'inferred confidence=0.8'],
    shown: 'What the change reaches: route (fact 1.0) -> client call -> SDK method -> AddItem -> Items (inferred 0.8), unknowns and caps.',
    caption: 'Real output of {version} on the full-stack FastAPI template, after a demo one-line edit to the create_item handler: what the change reaches.',
  },
  {
    name: 'mcp-endpoint-fastapi', repository: 'fastapi', command: 'graphvein mcp', mcp: ENDPOINT,
    text: ([r]) => {
      const s = r.structuredContent;
      const e = s.results[0];
      return answer(ENDPOINT[0], r, {
        tool: s.tool, freshness: pick(s.freshness, ['state']), request: pick(s.request, ['match', 'resolved']),
        results: [{
          method: e.method, served_paths: e.served_paths.map((p) => pick(p, ['path', 'scope'])), framework: e.framework,
          handler: { state: e.handler.state, node: nodeOf(e.handler.node), edge: pick(e.handler.edge, ['confidence', 'kind', 'provenance']) },
          callers: e.callers.map((c) => ({ ...nodeOf(c), claim: c.claim, edges: c.edges.map((x) => pick(x, ['confidence', 'kind', 'match', 'provenance'])) })),
          callers_precision: pick(e.callers_precision, ['label']),
        }],
        unknowns: s.unknowns.map((u) => pick(u, ['kind', 'row', 'text'])), assumptions: s.assumptions,
      });
    },
    expect: ['"read_items"', "ItemsService.readItems.GET '/api/v1/items/'", '"provenance": "fact"'],
    shown: 'One MCP session over stdio (graphvein mcp --structured-only): the tool endpoint with target GET /api/v1/items/, its one-line text summary and of the structured answer the fields tool, freshness.state, request (match, resolved), results[0] (method, served_paths, framework, handler, callers, callers_precision.label), unknowns and assumptions; other fields left out.',
    caption: 'Real answer of graphvein mcp ({version}) on the full-stack FastAPI template, abridged to the fields shown (values unchanged).',
  },
  {
    name: 'mcp-impact-fastapi', repository: 'fastapi', command: 'graphvein mcp', mcp: IMPACT,
    text: ([a, b]) => {
      const e = a.structuredContent.error;
      const s = b.structuredContent;
      return `${answer(IMPACT[0], a, { error: { code: e.code, message: e.message, candidates: (e.candidates || e.details.candidates).map((c) => c.identity || c) } })}\n${answer(IMPACT[1], b, {
        bounds: s.bounds.slice(0, 1).map((x) => pick(x, ['text'])),
        results: s.results.map((x) => pick(x, ['claim', 'qualified_name', 'kind', 'file', 'line', 'provenance', 'confidence'])),
        unknowns: s.unknowns.slice(0, 2).map((u) => pick(u, ['kind', 'text'])),
      })}`;
    },
    expect: ['"ambiguous"', 'depth cap reached (3)', '"claim": "may depend on"'],
    shown: `The same session: the tool impact with target create_item (refused as ambiguous, with both candidates), then with the identity ${CREATE}: the text summary and of the structured answer bounds[0].text, results (claim, qualified_name, kind, file, line, provenance, confidence) and the first two unknowns (kind, text); other fields left out.`,
    caption: 'Real answers of graphvein mcp ({version}) on the full-stack FastAPI template, abridged to the fields shown (values unchanged).',
  },
];

// The long clip of the features page.
const tour = {
  repository: 'langflow', scenario: 'langflow',
  files: { 'clip.webm': 'tour.webm', 'clip.mp4': 'tour.mp4', 'poster.png': 'tour-poster.png' },
  caption: 'langflow: routes, their callers and the flow between them.',
  posterAlt: 'The Overview page of Graphvein on langflow: its parts and the links between them, its interfaces with the routes and client calls linked, and what Graphvein could not read.',
  alt: "A {seconds}-second tour of Graphvein on langflow: the Overview, the Architecture map and a component's chain, a route with its frontend callers linked to it, the Flow from each caller to the handler and what it calls, and what Graphvein couldn't read.",
  shown: 'Recorded by scripts/hero (scenario langflow), light theme, 1440 x 900, version footer hidden.',
};

// The clip of the first screen and the README (clip.cjs). Its first frame
// is the trace of content/home.json.
const hero = {
  repository: 'langflow', edited: 'langflowEdit',
  captions: { callers: 'Who calls it', handler: 'What handles it', impact: 'What a change to add_user reaches' },
  caption: 'Sign-up in langflow, from the page to the tables.',
  posterAlt: 'Sign-up in langflow as a chain: the page SignUp, the call useAddUser, an inferred link of 0.9 to the route POST /api/v1/users/, its handler add_user, and the tables user and folder, which it may read and write.',
  alt: 'A clip of Graphvein on langflow: the sign-up from the page to the tables, the call to the route with its code, the handler with its code, and what a change to the handler reaches.',
  shown: 'Drawn by site/tools/clip.cjs: the trace of the home page, then parts of three screenshots of the app (Callers and Overview of the route with the code open, and Impact at depth 5 of a DEMO EDIT, a comment added to add_user in a copy).',
};

module.exports = { repositories, scenes, transcripts, tour, hero };
