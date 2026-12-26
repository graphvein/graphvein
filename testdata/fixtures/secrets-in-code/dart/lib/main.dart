import 'package:dio/dio.dart';

const token = '{{P:dart-const-token}}';

class Api {
  Future<void> items({String password = '{{P:dart-param-default}}'}) async {
    await Dio().get('https://svc:{{P:dart-user}}@api.example.net/api/items?token={{P:dart-query}}');
  }
}
