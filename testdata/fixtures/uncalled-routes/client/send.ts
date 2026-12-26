declare function targetOf(form: string): string;

export async function send(form: string) {
  await fetch(targetOf(form), { method: "PATCH" });
}

declare const selected: { path: string };

export async function download() {
  await fetch(`/files/${selected.path}`);
}
