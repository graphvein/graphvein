// A worker kept in the docs folder that no Compose file builds and that
// registers no route: scripts/build-images.sh builds its image, so its
// calls are production calls (row DS-P, image builds).
async function syncFlow() {
  await fetch('/flows/7');
}

syncFlow();
