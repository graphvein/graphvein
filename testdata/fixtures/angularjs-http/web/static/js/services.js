angular.module('shop.services', [])
  .factory('Orders', ['$http', function (http) {
    return {
      list: function () {
        return http.get('/api/orders/orders');
      },
      create: function (order) {
        return http.post('/api/orders/orders', order);
      }
    };
  }]);

function Users($http) {
  this.current = function (id) {
    return $http.get(`/api/users/${id}?full=1`);
  };
}
Users.$inject = ['$http'];
angular.module('shop.services').service('Users', Users);

angular.module('shop.unused', []).run(function ($http) {
  $http.get('/api/orders/orders');
});
