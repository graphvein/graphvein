const express=require('express');
function make(path,h){ const r=express.Router(); r.get(path,h); r.post('/fix',h); return r; }
const app=express(); app.use('/m',make('/one',(q,s)=>s.send('R1'))); app.use('/n',make('/two',(q,s)=>s.send('R2')));
app.listen(0);
