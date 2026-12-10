import yargs from 'yargs';

const cli = yargs(process.argv.slice(2));

function neverCalled() {
  cli.command('never', 'never called');
}

function early() {
  return;
  cli.command('after-return', 'after return');
}
early();

function thrower(): never {
  throw new Error('stop');
  cli.command('after-throw', 'after throw');
}

if (false) {
  cli.command('if-false', 'literal false');
}
while (false) {
  cli.command('while-false', 'literal false');
}
{
  const cli = { command(_: string) {} };
  cli.command('shadowed');
}
const closure = () => cli.command('closure', 'never called');
while (true) {
  cli.command('loop', 'forever');
}
cli.parse();
