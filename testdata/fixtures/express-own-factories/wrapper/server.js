const express = require('./shared/express');

const app = express('root');
app.use('/ghost', require('./api/app')());
app.lazyUse('/content', require('./late'));
app.get('/', (req, res) => res.json({}));
app.listen(3000);
