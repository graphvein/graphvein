import request from '../src/request';

declare const jest: { spyOn(object: unknown, name: string): unknown };
jest.spyOn(request, 'get');
export const inTest = () => request.get('/api/plain');
