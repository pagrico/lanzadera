"""Genera las capas del icono adaptativo de Android a partir del logo de Lanzadera.

Uso: python make_icon.py <logo.png> <carpeta_salida> [preview_dir]
Salida: icon_fg.png e icon_bg.png (1024x1024, lienzo de 108 dp) e icon_full.png.
"""
import sys
from PIL import Image, ImageDraw, ImageFilter

src, out = sys.argv[1], sys.argv[2]
prev = sys.argv[3] if len(sys.argv) > 3 else None
N = 1024
logo = Image.open(src).convert('RGBA').resize((N, N), Image.LANCZOS)

# Interior del logo sin el marco brillante: rectángulo redondeado con borde difuminado.
INSET, RADIUS, FEATHER = 70, 150, 26
mask = Image.new('L', (N, N), 0)
ImageDraw.Draw(mask).rounded_rectangle((INSET, INSET, N - INSET, N - INSET), RADIUS, fill=255)
mask = mask.filter(ImageFilter.GaussianBlur(FEATHER))
inner = Image.new('RGBA', (N, N), (0, 0, 0, 0))
inner.paste(logo, (0, 0), mask)

# Fondo: el propio interior muy desenfocado y oscurecido, para que el borde no se note.
bg = logo.crop((INSET, INSET, N - INSET, N - INSET)).resize((N, N), Image.LANCZOS)
bg = bg.filter(ImageFilter.GaussianBlur(90))
bg = Image.blend(Image.new('RGBA', (N, N), (3, 8, 28, 255)), bg, .55)
bg.putalpha(255)

# Delante: el dibujo a escala para que quepa en la zona visible (72 de 108 dp).
SCALE = 0.68
s = int(N * SCALE)
fg = Image.new('RGBA', (N, N), (0, 0, 0, 0))
fg.alpha_composite(inner.resize((s, s), Image.LANCZOS), ((N - s) // 2, (N - s) // 2))

fg.save(f'{out}/icon_fg.png')
bg.save(f'{out}/icon_bg.png')
full = bg.copy()
full.alpha_composite(fg)
full.save(f'{out}/icon_full.png')

if prev:
    vis = int(N * 72 / 108)
    off = (N - vis) // 2
    crop = full.crop((off, off, off + vis, off + vis)).resize((300, 300), Image.LANCZOS)
    sheet = Image.new('RGBA', (980, 340), (235, 235, 235, 255))
    for i, shape in enumerate(['circle', 'squircle', 'square']):
        m = Image.new('L', (300, 300), 0)
        d = ImageDraw.Draw(m)
        if shape == 'circle':
            d.ellipse((0, 0, 299, 299), fill=255)
        elif shape == 'squircle':
            d.rounded_rectangle((0, 0, 299, 299), 90, fill=255)
        else:
            d.rounded_rectangle((0, 0, 299, 299), 30, fill=255)
        sheet.paste(crop, (20 + i * 320, 20), m)
    sheet.save(f'{prev}/icono_nuevo.png')
print('ok')
