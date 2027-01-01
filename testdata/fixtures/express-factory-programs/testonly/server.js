const http=require('http'); const mk=require('./app'); const srv=http.createServer(mk()); srv.listen(0);
