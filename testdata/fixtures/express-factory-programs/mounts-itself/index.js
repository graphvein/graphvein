const mk=require('./mk'); const a=mk(); a.get('/x',(q,s)=>s.send('R1')); const b=mk(); b.get('/y',(q,s)=>s.send('R2'));
