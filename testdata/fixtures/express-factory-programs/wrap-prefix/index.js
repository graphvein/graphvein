const express=require('express');
const mk=require('./mk'); const app=express(); const r=mk(); r.get('/x',(q,s)=>s.send('R1')); app.use('/a',r); app.listen(0);
