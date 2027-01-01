const express=require('@x/core');
const a=express(); const r=express.Router(); r.get('/s',(q,s)=>s.send('R2')); a.get('/one',(q,s)=>s.send('R3')); a.use('/sh',r); a.listen(0);
