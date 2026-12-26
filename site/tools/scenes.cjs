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
  openwebui: { label: 'open-webui', members: [github('open-webui/open-webui', 'f8e9e6cef585b4bb83029d717ac4bef47ddb2a28')], large: true },
  seerr: { label: 'seerr', members: [github('seerr-team/seerr', '8331f36c919cf4af79ece4d308434fd8d7002390')] },
  fastapi: { label: 'fastapi', members: [github('fastapi/full-stack-fastapi-template', '1762adac607a1b29cfc4da129557780beea71616', 'fastapi')] },
  fastapiEdit: {
    label: 'fastapi',
    members: [github('fastapi/full-stack-fastapi-template', '1762adac607a1b29cfc4da129557780beea71616', 'fastapi')],
    demoEdit: replaceOnce('backend/app/api/routes/items.py', '    item = Item.model_validate(item_in, update={"owner_id": current_user.id})\n', '    item = Item.model_validate(item_in, update={"owner_id": current_user.id})\n    item.title = item.title.strip()\n'),
  },
  langflow: { label: 'langflow', members: [github('langflow-ai/langflow', '504c02fc47e76087b82b0e7cbe4186e9cdd916d4')], large: true },
  langflowEdit: {
    label: 'langflow',
    members: [github('langflow-ai/langflow', '504c02fc47e76087b82b0e7cbe4186e9cdd916d4')],
    large: true,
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
  const q = v.id('help-question').filter({ hasText: 'os.environ.get("LANGFLOW_URL")' }).first();
  await v.click(q.getByTestId('help-answer'));
  await v.settle(300);
};

const API_PAGE = '/features/apis-and-callers/';
const ARCHITECTURE_PAGE = '/features/architecture-and-flows/';
const CHANGES_PAGE = '/features/change-impact/';
const SCHEMA_PAGE = '/features/schema-and-data/';

const scenes = [
  {
    name: 'overview-owncast', repository: 'owncast', crop: id('overview-page'),
    take: (v) => v.open('#/overview'),
    expect: ['273', '326', '127', '165', '127 calls linked', '33', 'client calls not resolved'],
    caption: "Start from one page: the parts, the interfaces, and what it couldn't read.",
    alt: 'The Overview page of Graphvein on owncast: its two parts, a Go chi server and a web client linked by 127 HTTP calls, and their workspace libraries; its interfaces, 273 routes and 326 client calls of which 127 are linked; and what Graphvein could not read, counted.',
    shown: 'Overview of owncast: Parts, Interfaces, Data, What Graphvein could not read, Start here.',
  },
  {
    name: 'api-owncast-callers', repository: 'owncast', crop: API,
    take: (v) => tab(v, 'GET /api/config', 'callers'),
    expect: ['38% linked of 326 client calls', '127 linked', '2 unmatched', '14 dynamic', '19 wrapper', '165 no linked caller in production', 'Both callers rest on 1 assumption', 'ClientConfigService.getConfig'],
    caption: "On a messy repository, every call it couldn't link is counted by reason.",
    alt: "The API section on owncast: of 326 client calls, 127 linked, 2 unmatched, 14 dynamic and 19 behind a wrapper, and 165 routes with no linked caller in production; the route GET /api/config has two linked callers, and the one assumption both rest on is a line above them.",
    shown: 'owncast, API: the summary strip, the endpoint list, GET /api/config with its Callers tab.',
  },
  {
    name: 'flow-axum-downstream', repository: 'conduit', crop: DETAIL,
    take: async (v) => { await tab(v, 'POST /api/articles/{slug}/favorite', 'flow', 'axum', '&hops=1'); await v.click(v.page.getByRole('button', { name: /Handler \+ downstream/ })); },
    expect: ['favorite_article', 'article_by_id', 'article_favorite', 'Reads and writes · 1.0', 'No stored callers'],
    caption: 'From handler to the tables it reads and writes, one hop at a time.',
    alt: 'The Flow tab of POST /api/articles/{slug}/favorite in a Rust axum backend: the handler favorite_article calls article_by_id, which reads the tables article, user and follow; article_favorite is read and written, each edge labelled 1.0; a note says the route has no stored callers in this repository.',
    shown: 'Project conduit-rust, member axum: Flow at 1 hop, handler and downstream.',
  },
  {
    name: 'architecture-axum-link', repository: 'conduit', crop: MAP,
    take: (v) => v.open(`#/architecture?edge=${enc('e:c:.|repository:react')}`, '?repository=axum'),
    expect: ['Link · selected', '27', 'TLS', 'Unknown', 'sqlx schema'],
    caption: "Each link says what's proven, what's as written, and what's unknown.",
    alt: "The Architecture map of a project: the React repository calls the realworld-axum-sqlx server over 27 HTTP links; the selected link shows the protocol as proven, the router's layers as written in the source and TLS as unknown.",
    shown: 'Architecture of axum in project conduit-rust, the HTTP link from react selected.',
  },
  {
    name: 'schema-axum-article', repository: 'conduit', crop: id('table-detail'),
    take: (v) => v.open('#/schema', '?repository=axum'),
    expect: ['article', 'Complete', 'Precise', 'primary key (article_id)', 'on delete cascade'],
    caption: 'Tables, keys and cascades, read straight from the migrations.',
    alt: 'The Schema section on a sqlx migration set: the table article, Complete and Precise, with its primary and unique keys, related tables, and typed columns with their keys and an on-delete-cascade foreign key to user.',
    shown: 'Schema of axum: the table article.',
  },
  {
    name: 'schema-axum-assumptions', repository: 'conduit', crop: id('assumptions-tab', 'source-cards'),
    take: (v) => v.open('#/schema?tab=assumptions', '?repository=axum'),
    expect: ['Objects outside the set', 'Rows that rest on it (91)', 'no existing row breaks a constraint', 'Table list may be incomplete'],
    caption: 'Every assumption a table rests on, written out, with how many facts depend on it.',
    alt: "The Schema section's Assumptions tab on a sqlx migration set: each assumption the schema facts rest on, such as that no existing row breaks a constraint, with how many facts rest on it, and the warning that the table list may be incomplete.",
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
    name: 'project-axum-cross-repo-callers', repository: 'conduit', crop: DETAIL,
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
    expect: ['109 commands', 'Found, but not read: 146 commands', 'handler function not confirmed', 'accessibility'],
    caption: 'gh: 109 commands as one tree, and 146 more that were found but not read. No handler is claimed, since none is proven.',
    alt: 'The CLI tab of Graphvein on the GitHub CLI: the program gh and 109 of its cobra commands as a tree, with a line that says 146 more commands in 136 files were found but not read; each command is marked as registered only on some code paths and with its handler not confirmed, explained once in the legend.',
    shown: 'gh, API, CLI tab: the command tree.',
  },
  {
    name: 'mcp-slack-shares', repository: 'slack', crop: ENTRY,
    take: async (v) => { await v.open('#/api?transport=mcp'); await v.click(v.id('entry-row').filter({ hasText: 'conversations_history' })); },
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
    take: (v) => v.open('#/architecture'),
    expect: ['23 tools, all inferred', 'Next.js server', 'Prisma schema', 'api-client'],
    caption: 'umami: the MCP server beside the web server it reads from, its tools marked inferred.',
    alt: 'The Architecture map of umami: the MCP server package drawn beside the Next.js server and its database, with its 23 tools marked as all inferred.',
    shown: 'Architecture of umami, nothing selected.',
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
    expect: ['program ollama with 18 commands', 'cobra', 'handler function not confirmed', 'create', 'pull'],
    caption: 'ollama: its cobra commands as one tree. Their handlers are not proven, so none is claimed.',
    alt: 'The CLI tab of Graphvein on ollama: the program ollama and its 18 cobra commands as a tree, each marked as registered only on some code paths and with its handler not confirmed, explained once in the legend; the command create is selected.',
    shown: 'ollama, API, CLI tab: the command tree, create selected.',
  },
  {
    name: 'api-ollama-all', repository: 'ollama', spare: true, crop: id('summary-strip', 'endpoints-footer', 'entry-detail'),
    take: async (v) => { await v.open('#/api?transport=all'); await v.page.getByPlaceholder('Filter routes and commands').fill('create'); await v.settle(300); await v.click(v.id('all-entry-row')); },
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
    take: async (v) => { await v.open(`#/architecture?edge=${enc('e:c:cart|c:catalogue')}`); await v.zoom('.react-flow__node[data-id="c:catalogue"]', 122); },
    expect: ['Link · selected', 'catalogue', 'paypal.com', 'shipping', 'web', 'TLS'],
    caption: "robot-shop: its services, the web page's calls to them, and a public API as an external system.",
    alt: "The Architecture map on robot-shop: its services from the Compose file; the web page's calls reach the user, cart, shipping and catalogue services; the cart service's call to catalogue is selected and shows its protocol as proven, its middleware as written and TLS as unknown; paypal.com is an external system.",
    shown: 'Architecture of robot-shop, the link from cart to catalogue selected.',
  },
  {
    name: 'api-robot-shop-service-call', repository: 'robotshop', crop: PEEK,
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
    expect: ['Service', '31 routes', 'express, spring', '84% linked of 25 client calls', 'shipping', 'catalogue'],
    caption: 'robot-shop: each route with its service, and a filter for one of them.',
    alt: 'The API section on robot-shop, a repository of several services: 31 Express and Spring routes, each with the service it belongs to, among them GET /health of four services, and a Service filter above the list.',
    shown: 'robot-shop, API: the service filter and the service of each route.',
  },
  {
    name: 'api-robot-shop-spring', repository: 'robotshop', page: API_PAGE, section: 'Java: annotated Spring MVC controllers', crop: PEEK,
    take: async (v) => { await tab(v, 'POST /confirm/{id}', 'callers'); await v.click('peek-button'); },
    expect: ['/confirm/{id}', 'spring', 'Fact · 1.0', 'web/static/js/controller.js:352', 'Exact path match · 0.3', '/api/shipping/confirm/'],
    caption: "robot-shop: a Spring route, and the AngularJS call that reaches it through nginx.",
    alt: "The Spring route POST /confirm/{id} of robot-shop's shipping service, a fact, with one caller: an AngularJS $http call to /api/shipping/confirm/ in the web page, linked through nginx and labelled 'Exact path match · 0.3', with the code shown.",
    shown: 'robot-shop, API: POST /confirm/{id}, its caller in controller.js open.',
  },
  {
    name: 'api-robot-shop-no-caller', repository: 'robotshop', page: API_PAGE, section: 'A route without a linked caller', crop: DETAIL,
    take: async (v) => { await tab(v, 'GET /users', 'callers'); await v.page.getByText('Show what could not be followed').click(); await v.settle(200); },
    expect: ['No linked caller in production', 'Java or Kotlin and PHP HTTP clients, which Graphvein does not read', 'CatalogueService.php'],
    caption: 'robot-shop: no linked caller, and the client code that was not read.',
    alt: 'The route GET /users of robot-shop without a linked caller: Graphvein names a Java and a PHP HTTP client in the repository that it does not read and that may call the route, each with its file.',
    shown: 'robot-shop, API: GET /users, what could not be followed is open.',
  },
  {
    name: 'explorer-robot-shop-name-service', repository: 'robotshopUnnamed', demo: true, page: ARCHITECTURE_PAGE, section: 'A service that no deployment file names',
    crop: { x: 444, y: 100, w: 2392, h: 1080 },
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
    take: async (v) => { await v.open('#/changes?tab=impact&depth=5'); await v.click(v.page.getByRole('tab', { name: 'Impact' })); },
    expect: ['Storage.RemoveFeed', 'This change reaches 8 places within 5 steps', 'handler.removeFeedHandler', 'DELETE /v1/feeds/{feedID}', 'Fact · 1.0'],
    caption: 'miniflux: a demo edit to a Go method, the handlers that call it, and their routes.',
    alt: 'The Changes section on miniflux after a demo one-line edit to the method Storage.RemoveFeed: five functions that call it, directly or in two steps, and three routes whose handlers call it, among them DELETE /v1/feeds/{feedID}, each a fact with its file and line.',
    shown: 'Changes, DEMO EDIT (a comment added to Storage.RemoveFeed in a copy, not an upstream change): Impact at depth 5.',
  },
  // The three close-ups of the home page, about 380 CSS pixels wide there.
  {
    name: 'close-parts', repository: 'robotshop', group: 0, view: { width: 520, height: 1000 }, crop: (v) => v.around('text=/^user$/', -42, -14, 420, 262),
    take: (v) => v.open('#/overview'),
    expect: ['user', 'web', 'cart → catalogue', 'payment → user', '2 calls linked', 'web → cart', '5 calls linked'],
    caption: 'robot-shop: parts, and the calls between them.',
    alt: 'Part of the Overview of robot-shop: the parts user and web, and the links between parts, such as web to cart with 5 calls linked.',
    shown: 'Overview of robot-shop in a narrow window, the end of Parts.',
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
    name: 'architecture-langflow', repository: 'langflow', page: ARCHITECTURE_PAGE, section: 'The map, and what each link rests on', crop: MAP,
    take: (v) => v.open('#/architecture'),
    expect: ['langflow-base', '288 routes', 'HTTP 173', '180 client calls', 'SQL 553', '45 tables', 'External systems · 10', '38 links between 31 components'],
    caption: 'langflow: the parts of a large repository, the links between them, and the public APIs they call.',
    alt: "The Architecture map of langflow: the frontend, with 180 client calls, has 173 HTTP links to the FastAPI server langflow-base with its 288 routes, which has 553 SQL links to a database of 45 tables; the other packages and the public APIs they call are drawn with names and counts.",
    shown: 'Architecture of langflow, nothing selected, the map fitted into the window.',
  },
  {
    name: 'unread-langflow', repository: 'langflow', crop: id('unread-page'),
    take: async (v) => { await v.open('#/unread'); await v.click('help-toggle'); },
    expect: ['36', 'client calls not resolved', '39', 'routes with parts of their shape not read', '2,736', 'files with no fact stored', '24 questions'],
    caption: "What it couldn't read, counted up front instead of guessed.",
    alt: "What Graphvein couldn't read on langflow, production code only: no route without a full path, 36 client calls not resolved, 39 routes with parts of their shape not read and 2,736 files with no fact stored, each with its breakdown, below the collapsed list of questions that would help it read more.",
    shown: "Couldn't read on langflow, the panel Help Graphvein read more collapsed.",
  },
  {
    name: 'unread-langflow-help', repository: 'langflow', crop: id('help-panel'),
    take: help,
    expect: ['24 questions', 'LANGFLOW_URL', '111 calls build their URL on it', 'An external service, not in this project', 'a suggestion, not a link'],
    caption: "Questions it can't answer alone, each with the calls that depend on it.",
    alt: 'The Help Graphvein read more panel on langflow: a question about an environment variable that 111 calls build their URL on, open with its choices, an external service or a typed value, and a note that the path matches one route of the repository, a suggestion and not a link.',
    shown: "Couldn't read on langflow: the question about LANGFLOW_URL open at step 1.",
  },
  {
    name: 'unread-langflow-help-preview', repository: 'langflow', crop: id('help-panel'),
    take: async (v) => { await help(v); await v.click(v.id('help-preset').filter({ hasText: 'An external service' })); await v.click('help-preview'); await v.id('help-diff').waitFor(); },
    expect: ['Exact preview: 111 calls external', 'and 106 more', 'Confirm and write graphvein.yaml', 'unplaced'],
    caption: 'Every answer is previewed before anything is written.',
    alt: 'The preview of an answer on langflow: 111 calls marked as going to an external service, the first of them listed from unplaced to external, and the start of the change to graphvein.yaml, shown before anything is written.',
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
