// The scenes of the tour, one scenario per repository. Each scenario
// names the view the recording starts on and a run(rec) that walks the app
// (see record.cjs for the Recorder's actions). Captions are short and say
// only what the screen shows.
//
// The selectors name routes and components of the pinned checkouts listed
// in README.md; after re-indexing a newer checkout, check that they still
// exist (record.cjs stops with an error when a target is missing).
'use strict';

const sidebar = (label) => `nav a:has-text("${label}")`;

module.exports = {
  langflow: {
    start: '#/overview',
    async run(rec) {
      await rec.scene('overview', 'Overview of the langflow repository');
      await rec.hold(2300);

      await rec.scene('map', 'The parts in layers');
      await rec.click(sidebar('Architecture'), { settle: 500 });
      await rec.hold(1800);
      await rec.scene('component', 'A server, step by step');
      await rec.click('[data-box="c:src/backend/base"]', { settle: 500, until: '[data-testid="layer-steps"]' });
      await rec.hold(2000);

      await rec.scene('callers', 'Frontend calls linked to the route');
      await rec.click(sidebar('API'), { settle: 200 });
      await rec.page.locator('select').first().selectOption('src/frontend');
      await rec.settle(200);
      await rec.type('input[aria-label="Filter routes, procedures and commands"]', '/flows/');
      await rec.click('[aria-label^="HTTP GET /api/v1/flows/{flow_id},"]', { settle: 400 });
      await rec.hold(2000);

      await rec.scene('flow', 'From each caller to the handler');
      await rec.click('[role="tab"]:has-text("Flow")', { settle: 600 });
      await rec.hold(2300);
      await rec.scene('downstream', 'Then what the handler calls');
      await rec.click('button:has-text("Handler + downstream")', { settle: 600 });
      await rec.hold(1800);

      await rec.scene('unread', "What it couldn't read, and why");
      await rec.click(sidebar("Couldn't read"), { settle: 300, until: '[data-testid="unread-cause"]' });
      await rec.pointTo('[data-testid="unread-cause"]:has-text("client calls")');
      await rec.hold(2600);
    },
  },

  'open-webui': {
    start: '#/overview',
    async run(rec) {
      await rec.scene('overview', 'Open WebUI: 505 calls linked to routes');
      await rec.hold(2300);

      await rec.scene('callers', 'Four frontend calls, one route');
      await rec.click(sidebar('API'), { settle: 200 });
      await rec.type('input[aria-label="Filter routes, procedures and commands"]', '/api/config');
      await rec.click('[aria-label^="HTTP GET /api/config,"]', { settle: 400 });
      await rec.hold(2000);

      await rec.scene('flow', 'From the Svelte app to FastAPI');
      await rec.click('[role="tab"]:has-text("Flow")', { settle: 600 });
      await rec.hold(2300);
      await rec.scene('downstream', 'Then what the handler calls');
      await rec.click('button:has-text("Handler + downstream")', { settle: 600 });
      await rec.hold(2000);
    },
  },
};
