// Row DA-E7: what a test registers says nothing about the served app.
import express from 'express';
import { app } from './app.js';

app.use((req, res, next) => next());
const own = express();
own.use(express.json());
