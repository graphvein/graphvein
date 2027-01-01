const mk=require('../app'); const a=mk(); a.get('/t',(q,s)=>s.send('R2')); const m=require('express')(); m.use('/wrong',mk()); m.listen(0);
