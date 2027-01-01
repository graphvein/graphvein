const express=require('express');
const root=require('./mk')(); root.use('/a',require('./a')); root.use('/b',require('./b')()); root.listen(0);
