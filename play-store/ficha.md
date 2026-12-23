# Lanzadera en Google Play

**Aparcado el 23 de diciembre de 2026**: de momento la app se reparte solo por GitHub. Aquí queda lo que pide Play Console, listo para copiar.

Antes de subirla hay que **quitar el actualizador propio**, porque Google lo prohíbe: `updater.dart`, `update_card.dart`, `AppUpdate.kt`, los dos permisos de instalación del manifiesto y lo que dice la política de privacidad sobre GitHub. El commit `f31e613` es la versión preparada para Play. El archivo que se sube se genera con `flutter build appbundle --release`.

## 1. Crear la app

- Nombre: `Lanzadera`
- Idioma predeterminado: español (España)
- Aplicación, gratuita
- Correo de contacto: el que quieras que sea **público** en la ficha

El identificador `es.lanzadera.movil` queda fijado con la primera subida y ya no se puede cambiar.

## 2. Mantener la firma actual (antes de publicar en producción)

En la página de la firma de aplicaciones de Play, elige **Cambiar clave** y sube una copia de la nuestra (`APK/android/lanzadera.jks`) siguiendo las instrucciones de la pantalla. Así, quien tenga la 3.2.0 de GitHub podrá actualizar desde Play sin desinstalar. Si se deja la clave que crea Google, tendrá que desinstalarla y emparejar otra vez.

La contraseña está en `APK/android/key.properties`. No la compartas ni la subas a GitHub. Guarda una copia de los dos archivos fuera de este PC.

## 3. Ficha de la tienda

**Nombre** (máx. 30)

```
Lanzadera
```

**Descripción breve** (máx. 80)

```
Controla tu PC de juegos desde el móvil: juegos, pantallas, sonido, ratón y Deck
```

**Descripción completa** (máx. 4000)

```
Maneja tu PC de juegos sin levantarte del sofá. Lanzadera convierte el móvil en el mando de tu PC: abre juegos, cambia de pantalla, ajusta el sonido y mueve el ratón.

IMPORTANTE: necesitas el programa Lanzadera, gratuito, en un PC con Windows 10 u 11 conectado a la misma red. Descárgalo en github.com/pagrico/lanzadera. Si solo quieres ver cómo es la app, pulsa «Probar sin PC».

TU BIBLIOTECA
• Todos tus juegos con su carátula. Toca uno y se abre en el PC.
• Tiempo jugado, favoritos y últimos juegos.

DECK
• El móvil hace de botonera, con 15 teclas por página.
• Cada tecla puede encadenar varias acciones: cambiar de pantalla, esperar, poner el volumen y abrir una app.
• Teclas con datos en directo: procesador, gráfica, temperatura, memoria o reloj.
• Páginas que se abren solas con un juego.

WIDGETS
• Mando, Deck y Juegos en la pantalla de inicio, para usar el PC sin abrir la app.
• Botón de menú rápido en los ajustes rápidos.

PANTALLAS Y SONIDO
• Pasa del monitor a la tele con un toque.
• Elige la salida de sonido y ajusta el volumen de cada programa.
• Silencia el micrófono al momento.

RATÓN, TECLADO Y ENERGÍA
• Panel táctil con clic, desplazamiento y teclado.
• Bloquea, suspende o apaga el PC, también dentro de un rato.
• Enciende el PC por la red si tiene activado Wake-on-LAN.

PRIVACIDAD
• Sin cuentas, sin anuncios y sin estadísticas de uso.
• La app habla solo con tu PC, por tu red local.
• Cada móvil se empareja con un PIN.

Lanzadera es un proyecto independiente. Los juegos de las capturas son inventados.
```

**Imágenes**: `icono-512.png`, `grafico-1024x500.png` y las siete de `capturas/`, en orden.

**Categoría**: Herramientas

## 4. Contenido de la aplicación

- **Política de privacidad**: `https://github.com/pagrico/lanzadera/blob/main/APK/assets/privacidad.md`
- **Anuncios**: no
- **Acceso a la app** («Datos de inicio de sesión»): hay partes restringidas. Instrucciones:

```
Lanzadera is a remote control for a Windows PC running the free Lanzadera program on the same local network. No account or password is needed.

To review the app without a PC:
1. Open the app and scroll down.
2. Tap "Probar sin PC" (Try without a PC).
3. A built-in demo PC opens. All tabs work: Inicio (home), Juegos (games), Deck, Ratón (touchpad) and PC (sound and power).

The demo runs inside the phone. Home screen widgets need a real paired PC.
```

- **Clasificación de contenido**: categoría de utilidades y todo que no. No hay violencia, compras, chat ni contenido de otros usuarios.
- **Audiencia**: 13 años o más. Si se marcan edades inferiores, se aplican las normas para apps infantiles.
- **Noticias, salud, finanzas, administración pública**: no

**Seguridad de los datos**. Propuesta: la app **no recoge ni comparte** datos. No envía nada a servidores nuestros ni de terceros; solo habla con el PC del propio usuario.

> Google define «recoger» como sacar datos del dispositivo y su ayuda no dice qué pasa cuando van a otro equipo del mismo usuario. Por eso esta respuesta es una interpretación, y quien firma el formulario eres tú. Lo que llega al PC es el nombre del móvil, las órdenes y el texto que se escribe, sin cifrar por la red local.

## 5. Probadores y publicación

1. **Prueba interna**: sube el `.aab` y compruébalo en tu móvil.
2. **Prueba cerrada**: si la cuenta es personal y nueva, hacen falta al menos 12 personas apuntadas durante 14 días seguidos. Pide a alguna más por si alguien se va, y que la usen de verdad.
3. **Solicita acceso a producción** y cuenta qué han probado y qué has cambiado.

## 6. Cada versión nueva

1. Sube `version:` en `APK/pubspec.yaml`. El número que va detrás del `+` tiene que ser siempre mayor.
2. Ejecuta `flutter build appbundle --release` en la carpeta `APK`.
3. Sube `APK/build/app/outputs/bundle/release/app-release.aab` en Play Console. A los móviles les llega solo.

Novedades de la 3.3.0 (máx. 500):

```
• Primera versión en Google Play: a partir de ahora se actualiza desde aquí.
• «Probar sin PC»: una demostración para ver la app antes de instalar Lanzadera en el PC.
```
