const express=require('express');
class S{ constructor(p){ this.app=express(); this.r=express.Router(); this.r.get('/x',(q,s)=>s.send('R1')); this.app.use(p,this.r); } get(){ return this.app; } }
new S('/k').get().listen(0);
