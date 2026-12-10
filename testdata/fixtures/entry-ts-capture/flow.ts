import { Command } from 'commander';

const program = new Command();

function branches(x: number) {
  if (x > 1) {
    program.command('a');
  } else if (x) {
    program.command('b');
  } else {
    return;
  }
  outer: for (let i = 0; i < x; i++) {
    for (const k of [1, 2]) {
      if (k) continue outer;
      break outer;
    }
  }
  do { x--; } while (x > 0);
  switch (x) {
    case 0:
      program.command('zero');
    case 1:
      program.command('one');
      break;
    default:
      program.command('other');
  }
  try {
    program.command('try');
  } catch (err) {
    throw err;
  } finally {
    program.command('finally');
  }
  block: {
    break block;
  }
  return program;
}

branches(2);
program.parse();
