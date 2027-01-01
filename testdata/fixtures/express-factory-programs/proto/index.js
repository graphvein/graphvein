const express=require('express');
const m=require('./make'); const app=express(); app.use('/a',m()); app.use('/b',m.call()); 
app.listen(0);
