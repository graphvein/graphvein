import axios from 'axios';
import request from './request';
import { api } from './instance';
import { me, user } from './endpoints';

export const plain = () => request.get('/api/plain');
export const postPlain = () => request.post('/api/plain', { a: 1 });
export const direct = () => axios.get('/api/plain');
export const items = () => api.get('/items');
export const userDirect = () => axios.get(user());
export const meDirect = () => axios.get(me());
export const userUnderInstance = () => api.get(user());
export const userUnderConfig = () => axios.get(user(), { baseURL: '/svc' });
export const envUnderInstance = () => api.get(`${process.env.API_URL}/api/user`);
