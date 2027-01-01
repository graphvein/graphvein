const express=require('express');
module.exports=function(){ const r=express.Router(); r.get('/b',(q,s)=>s.send('R1')); return r; };
module.exports.v2=function(){ const r=express.Router(); r.get('/c',(q,s)=>s.send('R2')); return r; };
