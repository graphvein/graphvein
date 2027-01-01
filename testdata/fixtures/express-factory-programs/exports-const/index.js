const express=require('express');
const mk=require('./mk'); const app=express(); app.use('/a',mk()); app.use('/b',mk.extra()); app.listen(0);
