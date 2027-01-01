const express=require('express');
const r=express.Router(); r.get('/x',(q,s)=>s.send('R1'));
const mk=()=>express().use('/in',r);
mk().listen(0); const b=mk(); b.get('/y',(q,s)=>s.send('R2')); b.listen(0);
