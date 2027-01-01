const vhost = require('vhost');
const make = require('./make');
const app = make();
// The host and the login check in front of it are not read: no path.
app.use(vhost('admin.example.com', require('./admin')()));
app.get('/', (req, res) => res.json({}));
app.listen(3000);
