import type { Command as T } from 'commander';
import { Command, type Option, Command as Alias } from 'commander';
import * as yargsNs from 'yargs';
import def, { named, 'string-name' as str } from './local';
import './side';
import fs = require('fs');
import Inner = Space.Inner;
export { named as renamed, str };
export * from './all';
export * as everything from './all';
export { x as y } from './other';
export const a = 1, b = new Command();
export function exported() {}
export class Klass {}
export default new Command('default');
export type { T };
namespace Space {
  export const Inner = 1;
}
enum Kind { A = def(), B }
