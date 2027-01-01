const express=require('express');
function make(){ const r=express.Router(); r.route('/c').get((q,s)=>s.send('R1')); return r; }
const app=express();
const a=make(); a.route('/d').get((q,s)=>s.send('R2')); app.use('/a',a); app.use('/b',make());
app.listen(0);
