// Trap: an address that shows where a user and a password go.
exports.hints = ['MONGO_URL', 'mongodb://USER:PASSWORD@localhost:27017/app'];
// Trap: a word a request sends to ask for a new secret.
exports.renew = () => put({ url: '/hooks/1', secret: 'renewing' });
