const yargs = require('yargs')
yargs.command('pull', 'pull it', (y) => y.option('password', { default: '{{P:yargs-default}}', describe: 'pw' }), () => {}).parse()
