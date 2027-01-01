const mk=require('./mk'); const app=mk(); app.get('/x',(q,s)=>s.send('R1')); app.outer.listen(0);
