const express=require('express');
function make(){ const r=express.Router();
  const wrap=()=>{ const get=r.get.bind(r); r.get=(p,h)=>get('/v2'+p,h); }; wrap();
  return r; }
const app=express(); const a=make(); a.get('/x',(q,s)=>s.send('R1')); app.use('/a',a); app.listen(0);
