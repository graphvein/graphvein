const express=require('express');
function make(){ const r=express.Router(); r.get('/body',(q,s)=>s.send('R1')); return r; }
const app=express();
const rs={a:make(),b:make()};
rs.a.get('/a1',(q,s)=>s.send('R2')); rs.b.get('/b1',(q,s)=>s.send('R3'));
app.use('/a',rs.a); app.use('/b',rs.b);
app.listen(0);
