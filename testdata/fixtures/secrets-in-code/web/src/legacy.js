angular.module('shop', []).controller('Items', ['$http', function ($http) {
  $http.get('https://svc:{{P:angularjs-user}}@api.example.net/api/items?token={{P:angularjs-query}}')
}])
$.ajax({ url: 'https://svc:{{P:jquery-user}}@api.example.net/api/items?token={{P:jquery-query}}' })
