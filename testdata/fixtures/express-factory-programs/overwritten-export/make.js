const express=require('express');
module.exports=function(){ const r=express.Router(); r.get('/first',(q,s)=>s.send('R1')); return r; };
module.exports=function(){ const r=express.Router(); r.get('/second',(q,s)=>s.send('R2')); return r; };
