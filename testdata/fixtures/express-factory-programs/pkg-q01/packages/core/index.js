const express=require('express');
module.exports.makeApp=()=>{ const a=express(); a.get('/health',(q,s)=>s.send('R1')); return a; };
module.exports.shared=express.Router(); module.exports.shared.get('/s',(q,s)=>s.send('R2'));
