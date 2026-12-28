// The scenes of the tour, one scenario per repository. Each scenario
// names the view the recording starts on and a run(rec) that walks the app
// (see record.cjs for the Recorder's actions). Captions are short and say
// only what the screen shows.
//
// The selectors name routes and components of the pinned checkouts listed
// in README.md; after re-indexing a newer checkout, check that they still
// exist (record.cjs stops with an error when a target is missing).
'use strict';

// Pane of the Architecture map in a 1440 x 900 window: between the sidebar
// and the inspector, under the toolbar.
const MAP_CENTER = { x: 646, y: 520 };

const sidebar = (label) => `nav a:has-text("${label}")`;

// centerMap drags the map so that the midpoint of two nodes sits in the
// middle of the pane, then zooms there until the first node is `width` wide.
async function centerMap(rec, a, b, width) {
  const box = async (id) => rec.page.locator(`.react-flow__node[data-id="${id}"]`).boundingBox();
  const ba = await box(a);
  const bb = await box(b);
  const mx = (ba.x + ba.width / 2 + bb.x + bb.width / 2) / 2;
  const my = (ba.y + ba.height / 2 + bb.y + bb.height / 2) / 2;
  const grab = { x: 700, y: 820 };
  await rec.dragMap(grab, MAP_CENTER.x - mx, MAP_CENTER.y - my);
  await rec.zoomMap(a, width, MAP_CENTER);
}

module.exports = {
  langflow: {
    start: '#/overview',
    async run(rec) {
      await rec.scene('overview', 'Overview of the langflow repository');
      await rec.hold(2300);

      await rec.scene('map', 'The parts and their links');
      await rec.click(sidebar('Architecture'), { settle: 500 });
      await rec.click('button:has-text("Libraries")', { settle: 400 });
      await centerMap(rec, 'c:src/backend/base', 'c:src/frontend', 210);
      await rec.hold(700);
      await rec.scene('component', 'A component and its chain');
      await rec.click('.react-flow__node[data-id="c:src/backend/base"]', { settle: 500, until: 'text=/^Chain of /' });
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
