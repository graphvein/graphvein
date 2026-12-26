// Texts of the server put names of the code between backticks ("the
// environment variable `USER_HOST` is unset"). CodeText is the one way the
// pages show such a text; tooltips and accessible names, which hold no
// markup, take plainText (lib/words.ts).

import { codeParts } from "@/lib/words";

/** CodeText shows the `quoted` parts of a text as code. */
export function CodeText({ text }: { text: string }) {
  return (
    <>
      {codeParts(text).map((p, i) =>
        p.code ? (
          <code key={i} className="rounded-[4px] bg-code-bg box-decoration-clone px-[3px] font-mono text-[0.92em]">
            {p.text}
          </code>
        ) : (
          p.text
        ),
      )}
    </>
  );
}
