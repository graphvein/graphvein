(function (angular) {
  'use strict';
  var app = angular.module('shop', ['ngRoute', 'shop.services']);

  app.controller('OrderController', function ($scope, $http, $routeParams) {
    $http({ url: '/api/orders/orders/' + $routeParams.id, method: 'GET' }).then(show);

    $scope.cancel = function (order) {
      var url = '/api/orders/orders/' + order.id + '/lines/' + order.line;
      $http({ method: 'delete', url: url });
    };
    $scope.missing = function () {
      $http.put('/api/orders/nothing', {});
      $http.get('/api/old/orders');
      $http.get('/js/app.js');
    };
    $scope.unread = function (path, options) {
      $http.get(path);
      $http.get('orders.json');
      $http.get('https://api.example.com/orders');
      $http.get('/api/orders/orders', { cache: options.cache });
      $http(options);
    };
    $scope.dots = function () {
      $http.get('/api/orders/old/../orders');
      $http.get('/api/orders//orders');
    };
    function show(response) {
      $scope.order = response.data;
    }
  });
})(window.angular);
