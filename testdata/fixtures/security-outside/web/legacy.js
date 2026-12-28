$.get("http://ads.planted-banner.com/slot", function (slot) {
  document.title = slot.name;
});
$.getJSON("/status");
