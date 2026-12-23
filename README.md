<p align="center"><img src="APK/assets/icon.png" width="128" alt="Icono de Lanzadera"></p>

# Lanzadera

Administrador de juegos para Windows que se maneja igual de bien **con un mando desde el sofá** que **con ratón y teclado en un escritorio normal**, con **perfiles de pantallas** para pasar del monitor a la tele con un botón.

![Inicio de Lanzadera en el PC](docs/pc-inicio.jpg)

![La app del móvil: inicio, Deck, juegos y controles del PC](docs/movil.webp)

<sub>Los juegos de las capturas son inventados.</sub>

## Descargar

En [**Releases**](https://github.com/pagrico/lanzadera/releases/latest):

- **Instalar-Lanzadera.exe**: instalador normal, con accesos directos y desinstalador.
- **Lanzadera-portable.exe**: la misma aplicación sin instalar; guarda sus datos en una carpeta junto al `.exe`.
- **Lanzadera-movil.apk**: app para Android 7 o posterior. Está en la [versión 3.2.0](https://github.com/pagrico/lanzadera/releases/tag/v3.2.0), la última que se publica aquí: las siguientes llegarán por Google Play.

En el PC no hay que volver aquí: las versiones nuevas se instalan con un botón, en Ajustes › Actualizaciones.

> **Si tienes la app del móvil 1.3 o anterior**, desinstálala antes de instalar la 3.2 y vuelve a emparejar el móvil. Es solo esta vez: la app nueva va firmada con otra clave.

Necesita Windows 10 u 11 de 64 bits con Microsoft Edge WebView2 (Windows 11 ya lo trae).

El programa no está firmado digitalmente. Si sale «Windows protegió su PC», pulsa «Más información» y «Ejecutar de todas formas».

Lanzadera se ejecuta como administrador para que el mando pueda controlar cualquier ventana. Se desactiva en Ajustes › Ratón con el mando.

## Qué hace

- **Biblioteca**: importa los juegos de Steam, Epic Games, GOG Galaxy y Ubisoft Connect, y permite añadir cualquier `.exe`, acceso directo o juego web. Busca carátulas, fondos y logotipos.
- **Ficha de cada juego**: tráiler, capturas, logros de Steam, tiempo jugado, espacio en disco y notas.
- **Perfiles de pantallas**: cada modo guarda qué pantallas se encienden, su resolución, hercios y HDR, la salida de sonido y los programas que abre. Se cambia con el mando, un atajo o la bandeja, y cada juego puede activar el suyo.
- **Todo Windows con el mando**: ratón, teclado en pantalla y un menú rápido sobre cualquier juego, con mezclador de audio por programa. Funciona con mandos de Xbox y de PlayStation.
- **Actividad**: horas por semana, racha de días, calendario y juegos más jugados.
- **Multimedia**: YouTube, Netflix, Twitch, Spotify y cualquier web que añadas.
- **Domótica**: dispositivos y rutinas de tu cuenta de Alexa, mediante una conexión no oficial.

## La app del móvil

- **Deck**: el móvil hace de botonera. Cada página tiene 15 teclas y cada tecla puede encadenar varias acciones: cambiar de pantallas, esperar, poner el volumen, abrir un juego, pulsar un atajo o escribir un texto. Las teclas se encienden cuando lo suyo está activo y pueden mostrar datos del PC. Una página puede abrirse sola con un juego.
- **Widgets** para manejar el PC sin abrir la app:

  ![Widgets Mando, Deck y Juegos](docs/widgets.webp)

- **Biblioteca** con tus carátulas: toca un juego y se abre en el PC.
- **Estado del PC en directo**, modos de pantalla, salida de sonido y volumen de cada programa.
- **Ratón y teclado** táctiles.
- **Probar sin PC** (desde la 3.3): una demostración para ver la app antes de instalar nada en el PC.
- **Apagar o suspender dentro de un rato** y **encender el PC** por la red (con Wake-on-LAN activado).

Funciona por la red de casa y no recoge datos ([política de privacidad](APK/assets/privacidad.md)). Para emparejar un móvil: icono de Lanzadera en la bandeja › «Conectar un móvil…».

Los controles, los ajustes y las novedades de cada versión están en [LEEME.txt](LEEME.txt).

## Compilar

**Aplicación de Windows.** Con Go 1.22 o superior y Python 3 (las dependencias ya están en `Lanzadera-PC/third_party`):

```sh
sh Lanzadera-PC/src/build.sh
```

Los ejecutables quedan en `Lanzadera-PC/dist`. La interfaz se edita en `Lanzadera-PC/src/cmd/app/web/src`; `web/index.html` se genera a partir de ella.

**App de Android.** Con Flutter:

```sh
cd APK
flutter pub get
flutter build apk --release
```

Sin una clave propia en `APK/android/key.properties`, el APK sale con la firma de pruebas y no se puede instalar encima del publicado. El archivo para Google Play se genera con `APK/compilar-movil.bat`.

## Avisos

Lanzadera es un proyecto independiente, sin relación con Valve, Epic Games, Amazon ni las demás marcas que menciona. Las bibliotecas de `Lanzadera-PC/third_party` conservan sus propias licencias.
