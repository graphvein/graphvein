const express=require('express');
const {one,two}=require('./make');
const app=express();
const a=one(), b=two(); a.get('/a1',(q,s)=>s.send('R2')); b.get('/b1',(q,s)=>s.send('R3'));
app.use('/a',a); app.use('/b',b);
app.listen(0);
