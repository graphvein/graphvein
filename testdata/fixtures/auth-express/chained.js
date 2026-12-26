// Rows DA-E1 (calls chained on what use returns) and DA-E6 (param
// callbacks). Syntax only.
import express from 'express';
import { audit, requireAuth } from './mw.js';

export const chainedApp = express().use(audit);
const items = express.Router();
const name = pick();

chainedApp.use(requireAuth).use('/items', items);
chainedApp.param(['id', 'other'], loadItem);
items.param('id', loadItem).param('part', loadPart);
items.param(name, loadAny);
items.get('/:id', (req, res) => { res.json({}); });
items.get('/:id/:part', (req, res) => { res.json({}); });
items.get('/list', (req, res) => { res.json({}); });

function loadItem(req, res, next, id) { next(); }
function loadPart(req, res, next, part) { next(); }
function loadAny(req, res, next, value) { next(); }
function pick() { return process.env.NAME; }
