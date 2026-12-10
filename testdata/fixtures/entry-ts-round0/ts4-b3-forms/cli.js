#!/usr/bin/env node
const { Command } = require("commander");

class Store {
  constructor() {
    this.cache = {};
  }

  update(u) {
    Object.assign(this.cache, u);
    return this.cache;
  }
}

function Base() {}
Base.prototype.kind = "base";

function adopt(v) {
  v.__proto__ = Base.prototype;
  return v;
}

function tag(v) {
  Object.getPrototypeOf(v).tagged = true;
}

function mixin(C) {
  C.prototype.describe = function () {
    return "d";
  };
}

function Thing() {}
mixin(Thing);

function runA() {
  const store = new Store();
  store.update({ n: 1 });
  const v = adopt({});
  tag(v);
  if (v.kind === "base" && v.tagged && store.cache.n === 1 && new Thing().describe() === "d") {
    console.log("ran runA");
  }
}

const program = new Command("c");
program.command("a").action(runA);
program.parse();
