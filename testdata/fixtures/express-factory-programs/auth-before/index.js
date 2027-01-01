const express=require('express');
const auth=(q,s,n)=>{ if(!q.headers.authorization) return s.status(401).send('no'); n(); };
function make(){ const r=express.Router(); r.use(auth); r.get('/body',(q,s)=>s.send('R1')); return r; }
function open(){ const r=express.Router(); r.get('/body',(q,s)=>s.send('R2')); return r; }
const app=express();
const a=make(); a.get('/late',(q,s)=>s.send('R3'));
const b=make(); b.get('/late',(q,s)=>s.send('R4'));
const o=open(); o.use(auth); o.get('/late',(q,s)=>s.send('R5')); const o2=open(); o2.get('/late',(q,s)=>s.send('R6'));
app.use('/a',a); app.use('/b',b); app.use('/o',o); app.use('/o2',o2);
app.listen(0);
