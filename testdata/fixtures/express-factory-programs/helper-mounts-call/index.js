const express=require('express');
const root=express();
function mk(){ return express(); }
function at(p,a){ root.use(p,a); }
const a=mk(); a.get('/x',(q,s)=>s.send('R1')); at('/one',a); const b=mk(); b.get('/y',(q,s)=>s.send('R2')); at('/two',b); root.listen(0);
