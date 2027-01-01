const express=require('express');
const lib=require('./lib'); const app=express(); const a=lib.make(); a.get('/x',(q,s)=>s.send('R2')); app.use('/a',a); const b=lib.other(); b.get('/y',(q,s)=>s.send('R3')); app.use('/b',b); app.listen(0);
