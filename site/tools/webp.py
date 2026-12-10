"""Write the WebP copies of the website's screenshots.

Go's standard library has no WebP encoder, so the copies are made here and
committed next to their PNG in site/media. For every screenshot entry of
site/content/media.json this writes the whole screenshot, and its crop box
when it has one, at the display widths 800, 1200 and 1800 px (an image
narrower than 1800 px also at its own width, never larger), and records in
the entry the SHA-256 of the PNG and the widths written. The site build
(`go run .` in site/) refuses a copy that is missing, has another width,
or was made from another PNG or crop box.

Usage, from the repository root or site/ (Python 3 with Pillow):

    python3 site/tools/webp.py          # write what is missing or stale
    python3 site/tools/webp.py --force  # write every copy again
    python3 site/tools/webp.py site/testdata/fixture/site   # the tests' fixture

Copies of a screenshot at widths it no longer has are deleted. The crop is
cut here exactly as the build cuts it (site/crop.go): the box in source
pixels, no scaling. Quality 82, method 6: screenshots of text stay sharp
at about a fifth to a tenth of the PNG's size.
"""
import hashlib
import json
import pathlib
import sys

from PIL import Image

ARGS = [a for a in sys.argv[1:] if not a.startswith("--")]
# The site directory: site/ by default; the tests' fixture site is
# site/testdata/fixture/site.
SITE = pathlib.Path(ARGS[0]).resolve() if ARGS else pathlib.Path(__file__).resolve().parent.parent
MEDIA = SITE / "media"
MANIFEST = SITE / "content" / "media.json"
STD_WIDTHS = [800, 1200, 1800]
QUALITY = 82


def widths(w):
    """The widths of the copies of an image w pixels wide (webpWidths in
    site/webp.go)."""
    out = [sw for sw in STD_WIDTHS if sw < w]
    if w <= STD_WIDTHS[-1]:
        out.append(w)
    return out


def name(png, w):
    return f"{png[:-len('.png')]}-{w}w.webp"


def write(img, png, ws):
    for w in ws:
        out = img if img.width == w else img.resize((w, round(img.height * w / img.width)), Image.LANCZOS)
        out.save(MEDIA / name(png, w), "WEBP", quality=QUALITY, method=6)


def remove_stale(png, keep):
    stem = png[:-len(".png")]
    for p in MEDIA.glob(f"{stem}-*w.webp"):
        rest = p.name[len(stem) + 1:-len("w.webp")]
        if rest.isdigit() and int(rest) not in keep:
            p.unlink()
            print("removed", p.name)


def main():
    force = "--force" in sys.argv[1:]
    text = MANIFEST.read_text(encoding="utf-8")
    manifest = json.loads(text)
    for entry in manifest["files"]:
        if entry.get("kind") != "screenshot" or not entry["file"].endswith(".png"):
            continue
        png = entry["file"]
        data = (MEDIA / png).read_bytes()
        img = Image.open(MEDIA / png).convert("RGB")
        crop = entry.get("crop")
        record = {"png_sha256": hashlib.sha256(data).hexdigest(), "widths": widths(img.width)}
        if crop:
            record["crop_from"] = dict(crop)
            record["crop_widths"] = widths(crop["w"])
        crop_png = png[:-len(".png")] + "-crop.png"
        present = all((MEDIA / name(png, w)).exists() for w in record["widths"]) and all(
            (MEDIA / name(crop_png, w)).exists() for w in record.get("crop_widths", []))
        if force or entry.get("webp") != record or not present:
            write(img, png, record["widths"])
            if crop:
                box = (crop["x"], crop["y"], crop["x"] + crop["w"], crop["y"] + crop["h"])
                write(img.crop(box), crop_png, record["crop_widths"])
            print("wrote", png)
        remove_stale(png, record["widths"])
        remove_stale(crop_png, record.get("crop_widths", []) if crop else [])
        entry["webp"] = record
    out = json.dumps(manifest, indent=2, ensure_ascii=False) + "\n"
    if out != text:
        MANIFEST.write_text(out, encoding="utf-8")
        print("updated", MANIFEST)


if __name__ == "__main__":
    main()
