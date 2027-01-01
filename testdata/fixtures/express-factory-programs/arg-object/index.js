const express=require('express');
function mk({router=express.Router()}={}){ router.get('/d',(q,s)=>s.send('R1')); return router; }
const app=express(); app.use('/a',mk()); app.use('/b',mk({router:express.Router()})); app.listen(0);
