async function _delete(url: string) {
  return await fetch(url, { method: "DELETE" });
}

export default { delete: _delete };
