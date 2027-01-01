const { Router } = require("../http");
const usersRouter = Router();
usersRouter.get("/users", (req, res) => res.json([1]));
module.exports = usersRouter;
