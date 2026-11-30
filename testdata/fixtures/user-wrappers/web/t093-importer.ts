// T093: an importing module writes members of t093.ts's exported objects.
import { CFG, URLS } from './t093';
CFG.m = 'DELETE';
URLS.items = '/t088-ud/upload';
