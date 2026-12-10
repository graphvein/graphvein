import { Command } from 'commander';

function dec(target: unknown) {}

@dec
class Tool extends Command {
  static instance = new Tool();
  #secret = 1;
  declare marker: string;
  [computedKey] = 2;
  static {
    register(Tool.instance);
  }
  constructor(public readonly label: string, private other?: Command) {
    super(label);
  }
  get size() {
    return 1;
  }
  @dec
  run() {
    this.command('run');
  }
}

const Expr = class extends Command {};
abstract class Base {}
new Tool('x').parse();
