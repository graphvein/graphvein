import { Command, Option } from '@commander-js/extra-typings';

const program = new Command('tool');
program.command('dup').action(() => {});
program.command('dup').action(() => {});
program.addOption(new Option('-v, --verbose'));
program.option('-v, --verbose', 'twice');
program.command(name()).action(() => {});
program.requiredOption('-x <value>', 'x', process.env.X);
program.parse();

function name() {
  return 'dynamic';
}
