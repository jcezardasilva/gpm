"""Gera os arquivos da marca GPM (SVG, PNG e ICO) e os ícones da Microsoft Store. Requer Pillow e Chrome ou Edge.

    python assets/brand/build.py
"""
import math
import subprocess
import tempfile
from pathlib import Path

from PIL import Image

OUT = Path(__file__).resolve().parent
FRONTEND = OUT.parents[1] / "frontend"
STORE = OUT.parents[1] / "msix" / "Assets"
BLUE, INK, WHITE = "#5b8cff", "#14171d", "#ffffff"


def g_path(c, R, w, h, e, rc, cut=42):
    """G cuja barra é o braço direito de um direcional.

    c: centro, R: raio externo, w: espessura do anel, h: meia largura do braço,
    e: alcance do braço, rc: canto do braço, cut: ângulo da abertura.
    """
    r, a = R - w, math.radians(cut)
    n = lambda *v: " ".join(f"{x:.3f}".rstrip("0").rstrip(".") for x in v)
    ro, ri = math.sqrt(R * R - h * h), math.sqrt(r * r - h * h)
    k = f"a{n(rc, rc)} 0 0 0 "
    return (
        f"M{n(c + R * math.cos(a), c - R * math.sin(a))}"
        f"A{n(R, R)} 0 1 0 {n(c + ro, c - h)}"
        f"H{n(c + h)}V{n(c - e + rc)}{k}{n(-rc, -rc)}H{n(c - h + rc)}{k}{n(-rc, rc)}"
        f"V{n(c - h)}H{n(c - e + rc)}{k}{n(-rc, rc)}V{n(c + h - rc)}{k}{n(rc, rc)}"
        f"H{n(c - h)}V{n(c + e - rc)}{k}{n(rc, rc)}H{n(c + h - rc)}{k}{n(rc, -rc)}"
        f"V{n(c + h)}H{n(c + ri)}"
        f"A{n(r, r)} 0 1 1 {n(c + r * math.cos(a), c - r * math.sin(a))}Z"
    )


MARK = g_path(32, 27, 7.5, 4.75, 12.5, 1.75)
P = "M72 5h20a16.500 16.500 0 0 1 0 33H79.500v21H72ZM79.500 12.500v18H92a9 9 0 0 0 0-18Z"
M = "M118 5h8.500L142 30.500 157.500 5H166v54h-7.500V18.500L144.500 41.500h-5L125.500 18.500V59H118Z"


def svg(vb, body, title="GPM"):
    return f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="{vb}" role="img"><title>{title}</title>{body}</svg>\n'


def mark(color):
    return svg("4 4 56 56", f'<path fill="{color}" d="{MARK}"/>')


def logo(g, text):
    return svg("5 5 161 54", f'<path fill="{g}" d="{MARK}"/><path fill="{text}" fill-rule="evenodd" d="{P}{M}"/>')


def tile(size, radius, path):
    return svg(
        f"0 0 {size} {size}",
        '<defs><linearGradient id="t" x2="0" y2="1"><stop stop-color="#5b8cff"/><stop offset="1" stop-color="#3662e3"/></linearGradient></defs>'
        f'<rect width="{size}" height="{size}" rx="{radius}" fill="url(#t)"/><path fill="#fff" d="{path}"/>',
    )


APP = tile(64, 14, g_path(32, 22.5, 6.25, 4, 10.4, 1.5))
# Tamanhos pequenos: medidas em pixels inteiros para não borrar.
APP_SMALL = {
    16: tile(16, 3.5, g_path(8, 6.5, 1.6, 1, 3, 0.2)),
    20: tile(20, 4.5, g_path(10, 8, 2, 1, 4, 0.3)),
    24: tile(24, 5.5, g_path(12, 9.5, 2.4, 2, 5, 0.4)),
    32: tile(32, 7, g_path(16, 11.5, 3, 2, 6, 0.6)),
}
ICO_SIZES = (16, 20, 24, 32, 40, 48, 64, 128, 256)
TRAY = {
    16: (8, 8, 2, 1, 4, 0.2),
    20: (10, 10, 2.5, 2, 5, 0.3),
    24: (12, 12, 3, 2, 6, 0.4),
    32: (16, 16, 4.2, 3, 8, 0.8),
    48: (24, 24, 6.5, 4, 11, 1.3),
}


def tray(size, color):
    return svg(f"0 0 {size} {size}", f'<path fill="{color}" d="{g_path(*TRAY[size])}"/>')


def browser():
    for p in (r"C:\Program Files\Google\Chrome\Application\chrome.exe",
              r"C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe"):
        if Path(p).exists():
            return p
    raise SystemExit("Chrome ou Edge não encontrado")


def render(jobs):
    """Desenha todos os SVGs numa única captura transparente e recorta cada um."""
    boxes, page, y = {}, [], 0
    for key, (source, w, h) in jobs.items():
        boxes[key] = (0, y, w, y + h)
        page.append(source.replace(
            "<svg ", f'<svg width="{w}" height="{h}" style="position:absolute;left:0;top:{y}px" ', 1))
        y += h + 8
    width = max(w for _, w, _ in jobs.values())
    with tempfile.TemporaryDirectory(ignore_cleanup_errors=True) as d:
        d = Path(d)
        (d / "p.html").write_text("<!doctype html><meta charset=utf-8>" + "".join(page), encoding="utf-8")
        subprocess.run(
            [browser(), "--headless", "--disable-gpu", "--hide-scrollbars", "--force-device-scale-factor=1",
             "--default-background-color=00000000", f"--user-data-dir={d / 'u'}",
             f"--window-size={width + 50},{y + 200}", f"--screenshot={d / 'o.png'}",
             (d / "p.html").as_uri()],
            check=True, capture_output=True, timeout=60)
        with Image.open(d / "o.png") as im:
            sheet = im.convert("RGBA")
    return {key: sheet.crop(box) for key, box in boxes.items()}


def save_ico(path, frames):
    frames = sorted(frames, key=lambda f: -f.width)
    frames[0].save(path, sizes=[f.size for f in frames], append_images=frames[1:])


# Ícones do pacote: nome -> (lado da imagem, lado do desenho).
STORE_ICONS = {
    "StoreLogo.scale-100": (50, 50),
    "StoreLogo.scale-200": (100, 100),
    "Square44x44Logo.scale-100": (44, 44),
    "Square44x44Logo.scale-200": (88, 88),
    "Square150x150Logo.scale-100": (150, 80),
    "Square150x150Logo.scale-200": (300, 160),
    **{f"Square44x44Logo.targetsize-{s}{alt}": (s, s)
       for s in (16, 20, 24, 32, 48, 256) for alt in ("", "_altform-unplated", "_altform-lightunplated")},
}


def save_store_icons(icons):
    STORE.mkdir(parents=True, exist_ok=True)
    for name, (side, drawing) in STORE_ICONS.items():
        canvas = Image.new("RGBA", (side, side))
        canvas.paste(icons[drawing], ((side - drawing) // 2,) * 2)
        canvas.save(STORE / f"{name}.png")


def main():
    files = {
        "gpm-mark.svg": mark(BLUE),
        "gpm-icon.svg": APP,
        "gpm-logo-dark.svg": logo(BLUE, "#e6e8ee"),
        "gpm-logo-light.svg": logo("#3662e3", INK),
        "gpm-logo-mono.svg": logo("currentColor", "currentColor"),
    }
    for name, text in files.items():
        (OUT / name).write_text(text, encoding="utf-8")
    (FRONTEND / "favicon.svg").write_text(APP, encoding="utf-8")

    jobs = {("app", s): (APP_SMALL.get(s, APP), s, s) for s in {*ICO_SIZES, 512, *(d for _, d in STORE_ICONS.values())}}
    for s in TRAY:
        jobs["light", s] = (tray(s, INK), s, s)
        jobs["dark", s] = (tray(s, WHITE), s, s)
    for v in ("dark", "light"):
        jobs["logo", v] = (files[f"gpm-logo-{v}.svg"], 1288, 432)
    done = render(jobs)

    done["app", 512].save(OUT / "gpm-icon-512.png")
    for v in ("dark", "light"):
        done["logo", v].save(OUT / f"gpm-logo-{v}.png")
        save_ico(OUT / f"tray-{v}.ico", [im for (k, _), im in done.items() if k == v])
    save_ico(OUT / "gpm.ico", [im for (k, s), im in done.items() if k == "app" and s in ICO_SIZES])
    save_store_icons({s: im for (k, s), im in done.items() if k == "app"})


if __name__ == "__main__":
    main()
