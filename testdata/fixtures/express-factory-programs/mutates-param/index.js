const express=require('express');
function add(r){ r.get('/added',(q,s)=>s.send('R1')); return r; }
function make(){ const r=express.Router(); add(r); return r; }
const app=express();
app.use('/a',make()); app.use('/b',express.Router());
app.use('/c',add(express.Router()));
app.listen(0);
