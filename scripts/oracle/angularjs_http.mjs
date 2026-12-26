// Runs the reader's cases in AngularJS itself (angularjs_http.sh).
import { readFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { join } from 'node:path';
import { Script } from 'node:vm';

const [scratch, pagesFile, scriptsFile] = process.argv.slice(2);
const { JSDOM, VirtualConsole } = createRequire(join(scratch, 'package.json'))('jsdom');
const cases = JSON.parse(readFileSync(join(scratch, 'calls.json'), 'utf8'));
const pages = JSON.parse(readFileSync(pagesFile, 'utf8'));
const shared = JSON.parse(readFileSync(scriptsFile, 'utf8'));

// The free names the cases use.
const globals = `
var id = 7, x = 5, user = {name: 'ann'}, name = 'dyn', verb = 'PUT', base = '/base', options = {url: '/options'}, o = {}, s = '';
var other = {get: function () {}, module: function () { return {run: function () {}}; }};
function make() { return other; }
function send() {}
`;

const window = (html) => {
  const errors = [];
  const virtualConsole = new VirtualConsole();
  virtualConsole.on('jsdomError', (e) => errors.push(String(e.cause ?? e)));
  const dom = new JSDOM(html, { url: 'http://shop.example/shop/index.html', runScripts: 'outside-only', virtualConsole });
  return { win: dom.window, errors, dom };
};

// recorder replaces the transport, so a request is what $http hands it.
const recorder = `
var sent = [];
angular.module('probe', []).value('$httpBackend', function (method, url) {
  sent.push((method === 'JSONP' ? 'GET' : method) + ' ' + url.split('?')[0]);
});
`;

// drive creates everything the modules register, then settles $http's
// promises.
const drive = `
(function () {
  var list = ['ng', 'probe'], names = Object.keys(created);
  var injector = angular.injector(list.concat(names));
  var attempt = function (f) { try { f(); } catch (e) { failures.push(String(e)); } };
  names.forEach(function (name) {
    angular.module(name)._invokeQueue.forEach(function (entry) {
      var provider = entry[0], method = entry[1], key = entry[2][0];
      if (typeof key !== 'string') key = Object.keys(key)[0];
      attempt(function () {
        if (provider === '$controllerProvider') injector.get('$controller')(key, {$scope: {}});
        else if (provider === '$filterProvider') injector.get('$filter')(key);
        else if (provider === '$compileProvider') injector.get(key + 'Directive');
        else if (provider === '$provide' && method !== 'decorator') injector.get(key);
      });
    });
  });
  injector.get('$rootScope').$digest();
})();
`;
const track = `
var created = {}, failures = [];
(function () {
  var original = angular.module;
  angular.module = function (name, requires) {
    var m = original.apply(angular, arguments);
    if (requires && name !== 'probe') created[name] = true;
    return m;
  };
})();
`;

// matches compares a claimed "METHOD /a/{id}" with a sent request.
const matches = (claim, sent) => {
  const text = claim.replace(/[.*+?^$()|[\]\\]/g, '\\$&').replace(/\{[^}]*\}/g, '[^/]+');
  return new RegExp('^' + (claim.startsWith(' ') ? '[A-Z]+' : '') + text + '$').test(sent);
};

let compared = 0, claims = 0, unread = 0, disagreements = 0;
const notClaimed = [];
for (const version of ['1.6.7', '1.8.3']) {
  const angular = readFileSync(join(scratch, 'node_modules', 'angular-' + version, 'angular.js'), 'utf8');
  for (const c of cases) {
    const { win } = window('<html><head></head><body></body></html>');
    win.eval(angular);
    win.eval(globals + recorder + track);
    let failure = '';
    try {
      win.eval(c.source);
      win.eval(drive);
    } catch (e) {
      failure = String(e).split('\n')[0].slice(0, 120);
    }
    const sent = [...win.eval('sent')];
    compared++;
    const left = [...sent];
    for (const claim of c.calls ?? []) {
      if (claim.endsWith(' ?')) {
        unread++;
        continue;
      }
      claims++;
      const at = left.findIndex((r) => matches(claim, r));
      if (at < 0) {
        disagreements++;
        console.log(`DISAGREE ${version} ${c.name}: claimed ${claim}, sent ${JSON.stringify(sent)} ${failure}`);
      } else {
        left.splice(at, 1);
      }
    }
    if (left.length > 0 && !(c.calls ?? []).some((x) => x.endsWith(' ?'))) notClaimed.push(`${version} ${c.name}: ${left.join(', ')}`);
    win.close();
  }

  for (const c of shared) {
    const { win, dom } = window('<html ng-app="shop"><head></head><body>' + c.html + '</body></html>');
    const context = dom.getInternalVMContext();
    const run = (source) => new Script(source).runInContext(context);
    const texts = Object.keys(c.scripts).sort().map((name) => c.scripts[name]);
    for (const e of win.document.querySelectorAll('script')) {
      if (!e.src && !e.hasAttribute('nomodule')) texts.push(e.textContent);
    }
    let failure = '';
    try {
      [angular, recorder, track, ...texts, drive].forEach(run);
    } catch (e) {
      failure = String(e).split('\n')[0].slice(0, 120);
    }
    const sent = [...win.eval('sent')], left = [...sent];
    compared++;
    if (failure || win.document.baseURI !== win.location.href) {
      disagreements++;
      console.log(`DISAGREE ${version} ${c.name}: ${failure} base ${win.document.baseURI}`);
    }
    for (const claim of c.claims) {
      claims++;
      const at = left.indexOf(claim);
      if (at < 0) {
        disagreements++;
        console.log(`DISAGREE ${version} ${c.name}: claimed ${claim}, sent ${JSON.stringify(sent)}`);
      } else {
        left.splice(at, 1);
      }
    }
    if (left.length > 0) notClaimed.push(`${version} ${c.name}: ${left.join(', ')}`);
    win.close();
  }

  for (const p of pages) {
    const { win, errors } = window(p.html);
    win.eval(angular);
    win.eval(`angular.module('a', []); angular.module('b', []);`);
    if (win.document.readyState !== 'complete') await new Promise((done) => win.addEventListener('load', done));
    await new Promise((done) => win.setTimeout(done, 20));
    const found = win.eval(`(function () {
      var all = document.querySelectorAll('*');
      for (var i = 0; i < all.length; i++) {
        var data = angular.element(all[i]).data('$injector');
        if (data) {
          var element = all[i], app = '';
          ['ng-', 'data-ng-', 'ng:', 'x-ng-'].forEach(function (prefix) { app = app || element.getAttribute(prefix + 'app') || ''; });
          return {app: app, strict: !!data.strictDi};
        }
      }
      return {app: '', strict: false};
    })()`);
    compared++;
    if (found.app !== p.app || found.strict !== p.strict || errors.length > 0) {
      disagreements++;
      console.log(`DISAGREE ${version} page ${p.name}: read ${p.app} ${p.strict}, AngularJS ${found.app} ${found.strict} ${errors}`);
    }
    win.close();
  }
}
console.log(`compared ${compared} runs (${cases.length} call cases, ${pages.length} pages and ${shared.length} pages of several scripts in 2 versions): ${claims} claimed requests, ${unread} claims without a URL, ${disagreements} disagreements`);
console.log(`requests sent and not claimed (${notClaimed.length}):`);
for (const n of notClaimed) console.log('  ' + n);
process.exit(disagreements === 0 ? 0 : 1);
