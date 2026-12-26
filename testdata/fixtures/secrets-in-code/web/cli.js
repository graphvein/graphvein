#!/usr/bin/env node
const { Command } = require('commander')
const program = new Command('webtool')
program.command('push').description('Push to https://svc:{{P:commander-description}}@h.example.net')
  .option('--token <token>', 'the token', '{{P:commander-default}}')
  .option('--url <url>', 'the address', 'https://svc:{{P:commander-url}}@h.example.net/?token={{P:commander-url-query}}')
  .action((options) => fetch('https://svc:{{P:commander-call}}@api.example.net/api/items', options))
program.parse()
