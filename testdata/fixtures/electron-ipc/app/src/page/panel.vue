<script setup lang="ts">
const load = () => window.desktop.load("2");
</script>

<template>
  <button @click="load">Load</button>
</template>
