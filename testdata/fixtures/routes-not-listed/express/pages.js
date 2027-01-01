const { page } = require("./helpers");
const { list } = require("./api/handlers");

function more() {
  page("/more", list);
  page("/help", list);
}

more();
