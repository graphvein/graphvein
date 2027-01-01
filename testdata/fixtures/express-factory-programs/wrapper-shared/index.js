const express=require('./shared/express');
const app=express('site');
const r=express.Router('r'); r.get('/x',(q,s)=>s.send('R1'));
const r2=express.Router('r2'); r2.get('/x',(q,s)=>s.send('R2')); r2.use('/deep',r);
app.use('/one',r); app.use('/two',r2);
const adm=express('admin'); adm.get('/z',(q,s)=>s.send('R3')); app.use('/adm',adm);
app.listen(0);
