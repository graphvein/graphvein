const express=require('express');
const cache={};
function get(n){ return cache[n]||(cache[n]=express.Router()); }
const a=get('a'); a.get('/x',(q,s)=>s.send('R1'));
const b=get('b'); b.get('/y',(q,s)=>s.send('R2'));
const app=express(); app.use('/a',get('a')); app.use('/b',get('b'));
app.listen(0);
