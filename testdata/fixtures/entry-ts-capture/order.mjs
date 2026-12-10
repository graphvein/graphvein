#!/usr/bin/env node
import { Command } from 'commander';
import './side-effect.js';

hoisted();
const program = new Command();

function hoisted() {
  return typeof later;
}

var later = 1;
let tdz = 2;

class Late {
  static made = make();
}

function make() {
  return 1;
}

const lib = await import('./plugin.js');
lib.register(program);
const config = await loadConfig();
program.parse(process.argv);

async function loadConfig() {
  await null;
  return {};
}
