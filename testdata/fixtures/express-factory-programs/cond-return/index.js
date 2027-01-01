const express=require('express');
function make(k){ const a=express(); const b=express(); a.get('/a',(q,s)=>s.send('R1')); b.get('/b',(q,s)=>s.send('R2')); if(k) return a; return b; }
make(false).listen(0);
