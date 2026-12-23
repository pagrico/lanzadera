#!/usr/bin/env python3
# Une shell.html + style.css + los .js en web/index.html (la app lo incrusta).
import pathlib
d = pathlib.Path(__file__).parent / "cmd" / "app" / "web"
shell = (d / "src" / "shell.html").read_text(encoding="utf-8")
css = (d / "src" / "style.css").read_text(encoding="utf-8")
js = "\n".join((d / "src" / f).read_text(encoding="utf-8") for f in ("app.js", "juego.js", "actividad.js", "actualizar.js", "displays.js", "domotica.js"))
out = shell.replace("/*CSS*/", css).replace("/*JS*/", js)
(d / "index.html").write_text(out, encoding="utf-8")
print("index.html", len(out), "bytes")
