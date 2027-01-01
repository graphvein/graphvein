const express=require('express');
function mk(){ const r=express.Router(); r.get('/body',(q,s)=>s.send('R1')); return r; }
module.exports={one:mk,two:mk};
