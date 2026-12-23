# Lanzadera para el móvil

App de Android (Flutter) que controla Lanzadera en el PC por la red de casa.

- `lib/deck.dart`: páginas, teclas y acciones del Deck. Las ejecuta el PC (`Lanzadera-PC/src/cmd/app/remote_deck.go`).
- `lib/updater.dart`: actualizaciones desde las Releases de GitHub.
- `lib/demo.dart`: el PC inventado de «Probar sin PC».
- `assets/privacidad.md`: política de privacidad. La enseña la app.
- `android/app/src/main/kotlin/…`: widgets, instalador de actualizaciones y atajos.

`flutter build apk --release --target-platform android-arm,android-arm64`

La app no está en Google Play. Si algún día se publica, [`play-store/ficha.md`](../play-store/ficha.md) tiene los textos y los pasos.

Para publicar hacen falta `android/key.properties` y `android/lanzadera.jks`, que no están en el repositorio. Android solo instala una versión encima de otra si las dos llevan la misma clave.
