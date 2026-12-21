// Example (version 1.0): delete a flow.
async function deleteFlow() {
  await fetch('/flows/42', { method: 'DELETE' });
}
