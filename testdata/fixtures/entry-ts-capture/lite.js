const helper = require('./helper');

function register(program) {
  program.command('from-helper');
  if (process.env.CI) {
    process.exit(0);
  }
  setTimeout(() => program.command('late'), 0);
  return program;
}

async function release(client, key) {
  return client.eval('return 1', { keys: [key] });
}

module.exports = { register, release };
