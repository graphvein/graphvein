'use strict';
const { Command } = require('commander');
const helper = require('./helper');
const dynamicName = require(process.env.PLUGIN);

const program = new Command();
helper.addCommands(program);
module.exports = program;
exports.other = 1;
program.parse();
