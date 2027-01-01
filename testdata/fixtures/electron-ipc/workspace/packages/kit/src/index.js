const { ipcRenderer } = require("electron");

// Which of the two apps runs this is not known.
exports.name = () => ipcRenderer.invoke("app:name");
// A page of the player.
exports.play = () => window.player.play();
