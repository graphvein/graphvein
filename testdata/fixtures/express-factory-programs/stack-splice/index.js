const express=require('express');
function mk(){ const r=express.Router({mergeParams:true,caseSensitive:true}); r.get(['/b','/c'],(q,s)=>s.send('R1')); return r; }
const app=express(); app.use(['/a','/z'],mk()); const s=mk(); s.get(['/q','/w'],(q,s)=>s.send('R2')); app.use(['/k','/l'],s); app.listen(0);
