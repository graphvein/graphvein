const express=require('express');
function make(){ const r=express.Router(); const get=r.get.bind(r);
  ['get'].forEach(m=>{ r[m]=(p,...h)=>get('/v1'+p,...h); });
  return r; }
const app=express(); const a=make(); a.get('/x',(q,s)=>s.send('R1')); app.use('/a',a); app.listen(0);
