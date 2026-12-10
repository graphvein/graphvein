const { Command } = require('commander');
const program = new Command();

const program2 = program;
program2.command('escaped');
program['command']('string-key');
program[method]('computed');
program.default = 1;
const opts = {
  __proto__: base,
  [key]: 1,
  ['lit']: 2,
  'quoted-key': 3,
  42: 4,
  delete: 5,
  get hidden() { return true; },
  set hidden(v) {},
  ...extra,
  shorthand,
  method() {},
};
Object.assign(program, opts);
Object.defineProperty(program, 'name', { value: 'x' });
const { commands, ...rest } = program;
delete program.commands;
with (program) {
  command('with');
}
eval('program.command("eval")');
(0, eval)('1');
globalThis.eval('2');
redis.eval('return 1', 0);
new Function('return 1')();
globalThis.program = program;
program.command.call(program, 'call');
function sloppy(p) {
  arguments[0] = null;
  return p;
}
program.parse();
