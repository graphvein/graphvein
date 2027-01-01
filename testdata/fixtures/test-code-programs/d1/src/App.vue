<script setup>
import { feed } from "./stories/feed.js";
feed();
const all = import.meta.glob("./stories/*.js");
const w = new Worker(new URL("./stories/one.js", import.meta.url));
</script>
<template><p/></template>
