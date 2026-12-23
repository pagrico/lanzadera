# Lanzadera para el móvil

App de Android (Flutter) que controla Lanzadera en el PC por la red de casa.

- `lib/deck.dart`: páginas, teclas y acciones del Deck. Las ejecuta el PC (`Lanzadera-PC/src/cmd/app/remote_deck.go`).
- `lib/demo.dart`: el PC inventado de «Probar sin PC».
- `assets/privacidad.md`: política de privacidad. La enseña la app y la enlaza Google Play.
- `android/app/src/main/kotlin/…`: widgets y atajos.

Las actualizaciones llegan por Google Play: `compilar-movil.bat` genera el `.aab` y [`play-store/ficha.md`](../play-store/ficha.md) tiene los textos y los pasos.

Para publicar hacen falta `android/key.properties` y `android/lanzadera.jks`, que no están en el repositorio. Android solo instala una versión encima de otra si las dos llevan la misma clave.
