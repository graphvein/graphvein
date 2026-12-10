import { Command } from 'commander';

const program = new Command();
const maybe: Command | undefined = undefined;
let named = '';

flag && program.command('and');
flag || program.command('or');
flag ?? program.command('nullish');
false && program.command('never-and');
'x' || program.command('never-or');
maybe?.command('optional');
maybe?.command('x').alias('y');
program.hook?.('preAction', () => {});
const pick = flag ? program.command('then') : program.command('else');
const fixed = true ? program.command('kept') : program.command('dropped');
named &&= program.name();
named ||= 'fallback';
named ??= program.name();

function withDefaults(p = program.command('param-default'), { q = program.command('pattern-default') } = {}) {
  return [p, q];
}

switch (flag) {
  case program.name():
    break;
}
for (let i = 0; i < 1; program.command('increment')) {
  i++;
}
program.parse();
