const express=require('express');
function make(o){ const r=express.Router(); r.get('/a',(q,s)=>s.send('R1')); if(o.x){ r.get('/b',(q,s)=>s.send('R2')); } return r; }
const app=express(); app.use('/m',make({x:1})); app.use('/n',make({}));
app.listen(0);
