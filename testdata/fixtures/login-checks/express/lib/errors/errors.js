class ApiError extends Error {
  constructor(message, statusCode) {
    super(message);
    this.statusCode = statusCode ?? 500;
  }
}

class Unauthorized extends ApiError {
  constructor() {
    super("login", 401);
  }
}

module.exports = { ApiError, Unauthorized };
