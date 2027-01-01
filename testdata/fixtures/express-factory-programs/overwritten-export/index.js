const express=require('express');
const app=express(); app.use('/m',require('./make')()); app.use('/n',require('./make')());
app.listen(0);
