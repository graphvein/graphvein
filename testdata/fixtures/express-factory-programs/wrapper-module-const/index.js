const express=require('./shared/express');
const app=express();
const r=express.Router(); r.get('/x',(q,s)=>s.send('R1'));
const r2=express.Router(); r2.get('/y',(q,s)=>s.send('R2'));
app.use('/one',r); app.use('/two',r2);
app.listen(0);
