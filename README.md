# PULSE 0.3 · ES/EN

## Español
[Descargar PULSE 0.3 para Windows x64](https://github.com/desechohDesHumumano25-code/Pulse/releases/tag/v0.3.0)

PULSE es un reproductor de música experimental para Windows x64. Esta versión mantiene los temas claro y oscuro y añade un botón **Idioma: ES** para alternar entre español e inglés. Es una sola aplicación: no hace falta instalar dos versiones. Arranca en español si aún no elegiste idioma.

1. Cierra la versión anterior, descomprime este ZIP en otra carpeta y abre `PULSE.exe`.
2. Reproduce un WAV, pulsa **Idioma: ES** y comprueba que los textos pasen a inglés sin interrumpir el audio.
3. Cierra y vuelve a abrir PULSE para comprobar que conserva el idioma. Pulsa **Language: EN** para volver al español.

El tema, el idioma y la biblioteca se guardan por separado. La biblioteca existente se comparte con PULSE 0.2. Los diálogos del sistema siguen usando el idioma de Windows. Los paquetes de traducción `lang/es.json` y `lang/en.json` se incorporan al compilar. Se incluyen las condiciones de distribución del toolchain Go en `Go-LICENSE.txt`.

Compilado para Windows x64 desde Linux con Go 1.23.2. Las diez pruebas multiplataforma pasaron en Linux. Sax confirmó que la compilación 0.3 funciona en Windows.

### En el código, todavía sin descarga nueva

- Si la biblioteca está dañada, guarda el original aparte y recupera las canciones legibles.
- Si se pierde la salida de audio, queda en pausa. Sigue al pulsar **Pausa / seguir**. Se probó simulada, sin desenchufar auriculares.
- Se ajusta a la escala de Windows y avisa cuando muestra solo las primeras 2000 canciones.

## English
[Download PULSE 0.3 for Windows x64](https://github.com/desechohDesHumumano25-code/Pulse/releases/tag/v0.3.0)

PULSE is an experimental music player for 64-bit Windows. This version keeps the light and dark themes and adds a language button to switch between Spanish and English. Both languages are in the same app. It starts in Spanish if you haven't selected a language yet.

1. Close the previous version, extract this ZIP to another folder, and open `PULSE.exe`.
2. Play a WAV file, select **Idioma: ES**, and check that the UI switches to English without interrupting playback.
3. Close and reopen PULSE to check that it remembers the language. Select **Language: EN** to switch back to Spanish.

The theme, language and music library are stored separately. This version shares the existing library with PULSE 0.2. System dialogs still use the Windows display language. The translation packs `lang/es.json` and `lang/en.json` are embedded at build time. See `Go-LICENSE.txt` for the Go toolchain's distribution terms.

Built for 64-bit Windows from Linux with Go 1.23.2. All ten cross-platform tests passed on Linux. Sax confirmed this 0.3 build worked on Windows.

### In the source, not in a download yet

- If the library file is damaged, the original is set aside and the readable tracks are recovered.
- If the audio output is lost, playback pauses. Press **Pause / resume** to continue. Tested by simulation, without unplugging headphones.
- It follows Windows display scaling and says when only the first 2000 tracks are shown.

## Licencia / License

[PolyForm Noncommercial 1.0.0](LICENSE). Puedes usar, modificar y compartir Pulse sin fines comerciales, conservando la línea `Required Notice` que nombra a Sax.

You may use, change and share Pulse for noncommercial purposes, keeping the `Required Notice` line that credits Sax.

La licencia de Go (`Go-LICENSE.txt`) cubre solo las piezas de Go. / Go-LICENSE.txt covers only the Go components.
