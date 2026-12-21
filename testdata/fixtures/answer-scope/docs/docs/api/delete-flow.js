// Example: delete a flow.
async function deleteFlow() {
  await fetch('/flows/42', { method: 'DELETE' });
}

fetch('/health');
