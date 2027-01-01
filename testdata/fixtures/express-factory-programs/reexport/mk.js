const express=require('express');
module.exports=function(){ const r=express.Router(); r.get('/b',(q,s)=>s.send('R1')); return r; };
