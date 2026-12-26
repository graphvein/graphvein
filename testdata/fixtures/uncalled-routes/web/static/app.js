function load() {
  $.ajax({ url: "/api/user/uniqueid", type: "GET" }).done(function (r) {
    $("#id").text(r.id);
  });
}

function history(id) {
  var url = "/api/user/history/" + id;
  $.getJSON(url, function (orders) {
    $("#orders").text(orders.length);
  });
}

function login(form) {
  $.post("/api/user/login", form);
}

function save(target, settings) {
  $.ajax({ url: target, type: "PUT", data: settings });
}

function status() {
  $.get("https://api.example.org/health");
}
