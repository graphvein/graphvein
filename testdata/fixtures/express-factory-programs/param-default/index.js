const express=require('express');
function make(prefix='/api'){ const r=express.Router(); r.get(prefix+'/x',(q,s)=>s.send('R1')); r.get(prefix,(q,s)=>s.send('R2')); return r; }
const app=express();
app.use(make('/v2'));
app.listen(0);
