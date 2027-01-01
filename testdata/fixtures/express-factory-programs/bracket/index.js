const express=require('express');
const {v2}=require('./mk'); const mk=require('./mk'); const app=express(); app.use('/a',new mk()); app.use('/b',v2()); app.use('/c',mk['v2']()); app.listen(0);
