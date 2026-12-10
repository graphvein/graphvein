#!/usr/bin/env node
const { Command } = require("commander");

class Reply {
  text() {
    return "x";
  }
}

class Fake {
  constructor(items) {
    this.items = items;
  }

  next() {
    return this.items.shift();
  }

  get() {
    const reply = this.next();
    Object.setPrototypeOf(reply, Reply.prototype);
    return reply;
  }
}

function runA() {
  const fake = new Fake([{}]);
  if (fake.get().text() === "x") {
    console.log("ran runA");
  }
}

const program = new Command("c");
program.command("a").action(runA);
program.parse();
