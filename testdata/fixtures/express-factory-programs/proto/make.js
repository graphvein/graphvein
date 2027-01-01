const express=require('express');
module.exports=function(){ const r=express.Router(); r.get('/f',(q,s)=>s.send('R1')); return r; };
module.exports.call=function(){ const r=express.Router(); r.get('/g',(q,s)=>s.send('R2')); return r; };
