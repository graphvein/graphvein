const express=require('express');
const make=module.exports=function(){ const r=express.Router(); r.get('/b',(q,s)=>s.send('R1')); return r; };
make.extra=function(){ const r=make(); r.get('/e',(q,s)=>s.send('R2')); return r; };
