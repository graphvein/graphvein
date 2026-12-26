import { HttpClient } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { config } from 'app/config';

export class ItemsBase {
  protected readonly resourceUrl = `${config.api}/items`;
}

export class ItemsService extends ItemsBase {
  private readonly http = inject(HttpClient);
  private readonly root = '/api';
  private readonly ownUrl = this.root + '/items';

  all() { return this.http.get(this.resourceUrl); }
  one(id: string) { return this.http.get(`${this.resourceUrl}/${id}`); }
  own() { return this.http.get(this.ownUrl); }
}

export class ListService {
  private readonly http = inject(HttpClient);
  private readonly early = this.late + '/items';
  private readonly late = '/api';

  ordered() { return this.http.get(this.early); }
}

export class SetService {
  private readonly http = inject(HttpClient);
  private readonly url: string;
  constructor() { this.url = '/api/items'; }

  set() { return this.http.get(this.url); }
}

@Injectable() export class ApiService {
  private readonly http = inject(HttpClient);
  private readonly root = '/api';

  get(path: string) { return this.http.get(this.root + path); }
}

export class PathService {
  private readonly api = inject(ApiService);

  list() { return this.api.get('/items'); }
}

export class OpenService {
  private readonly http = inject(HttpClient);
  address = '/api/items';

  open() { return this.http.get(this.address); }
}

export function redirect(service: OpenService) {
  service.address = '/v2/items';
}

export class WrittenService {
  private readonly http = inject(HttpClient);
  private place = '/api/items';

  written() { this.place = '/v2/items'; return this.http.get(this.place); }
}

export class ReplaceableService {
  protected readonly http = inject(HttpClient);
  protected readonly target: string = '/api/items';

  replaced() { return this.http.get(this.target); }
}

export class ReplacedService extends ReplaceableService {
  protected override readonly target = '/v2/items';
}
