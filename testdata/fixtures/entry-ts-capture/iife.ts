import { Command } from 'commander';

(function () {
  const program = new Command();
  program.command('iife');
  program.parse();
})();

(() => {
  new Command().parse();
})();

const stored = function namedExpr() {};
[1, 2].forEach((n) => console.log(n));
export default () => {};
