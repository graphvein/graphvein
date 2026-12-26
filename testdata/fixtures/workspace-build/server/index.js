const { start, helper } = require('@ws/server-kit');
const sdk = require('@ws/server-kit/sdk');
const shared = require('@ws/shared');
const { paint } = require('@ws/fixed');
const { getSite } = require('@ws/api-client');
const main = require('@ws/server-kit').default;
const missing = require('@ws/server-kit/missing');
const globbed = require('@ws/globbed');
const scripted = require('@ws/scripted');

function run() {
  start('a');
  helper();
  sdk.connect();
  shared.load('1');
  paint();
  getSite('1');
  main();
}

module.exports = { run, missing, globbed, scripted };
