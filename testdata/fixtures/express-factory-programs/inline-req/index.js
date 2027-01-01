const app=require('express')();
const r=require('express').Router();
r.get('/x',(q,s)=>s.send('R1')); app.use('/i',r);
require('express')().use('/lost',r);
app.get('/y',(q,s)=>s.send('R2'));
app.listen(0);
