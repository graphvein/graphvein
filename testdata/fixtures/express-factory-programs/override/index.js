const express=require('express');
function make(){ let r=express.Router(); r.get('/old',(q,s)=>s.send('R1')); r=express.Router(); r.get('/new',(q,s)=>s.send('R2')); return r; }
const app=express(); app.use('/m',make()); app.use('/n',make());
app.listen(0);
