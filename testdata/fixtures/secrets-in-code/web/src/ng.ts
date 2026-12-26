import { Injectable, Component } from '@angular/core'
import { HttpClient } from '@angular/common/http'

@Injectable({ providedIn: 'root' })
export class ItemsService {
  private base = 'https://svc:{{P:ng-base}}@api.example.net'
  constructor(private http: HttpClient) {}
  list() { return this.http.get(this.base + '/api/items?token={{P:ng-query}}') }
}

@Component({ selector: 'app-items', template: `<a href="https://svc:{{P:ng-inline-template}}@api.example.net/x">x</a>` })
export class ItemsComponent {}

@Component({ selector: 'app-page', templateUrl: './page.html' })
export class PageComponent {}
