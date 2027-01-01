const express=require('express');
function make(path){ const app=express(); const r=express.Router(); r.get('/x',(q,s)=>s.send('R1')); app.use(path,r); return app; }
make('/v2').listen(0);
