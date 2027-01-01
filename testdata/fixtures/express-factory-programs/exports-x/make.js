const express=require('express');
module.exports=function(){ const r=express.Router(); r.get('/body',(q,s)=>s.send('R1')); return r; };
exports.admin=function(){ const r=express.Router(); r.get('/admin',(q,s)=>s.send('R2')); return r; };
