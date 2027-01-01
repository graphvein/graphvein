const express=require('express');
let made;
function make(){ made=made||express.Router(); return made; }
const app=express(); const a=make(); a.get('/a',(q,s)=>s.send('R2')); const b=make(); b.get('/b',(q,s)=>s.send('R3'));
app.use('/x',a); app.use('/y',b);
app.listen(0);
