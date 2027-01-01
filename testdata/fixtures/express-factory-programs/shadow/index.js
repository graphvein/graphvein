const express=require('express');
function make(express){ const r=express.Router(); r.get('/x',(q,s)=>s.send('R1')); return r; }
const fake={Router:()=>{const r=express.Router(); return {get:(p,h)=>r.get('/pre'+p,h),r}}};
const app=express(); app.use('/a',make(fake).r); app.listen(0);
