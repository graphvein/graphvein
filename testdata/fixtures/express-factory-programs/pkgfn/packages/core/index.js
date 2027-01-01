const express=require('express');
module.exports=()=>{ const a=express(); a.get('/health',(q,s)=>s.send('R1')); return a; };
module.exports.Router=()=>express.Router();
