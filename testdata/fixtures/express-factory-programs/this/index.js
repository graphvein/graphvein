const express=require('express');
const o={ make(){ const r=express.Router(); r.get('/b',(q,s)=>s.send('R1')); return r; }, make2:function(){ const r=express.Router(); r.get('/c',(q,s)=>s.send('R2')); return r; } };
const app=express(); app.use('/a',o.make()); app.use('/b',o.make2()); app.listen(0);
