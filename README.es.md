# Sonora

[简体中文](README.md) | [English](README.en.md) | [日本語](README.ja.md) | [한국어](README.ko.md) | **Español**

Sonora es un reproductor de escritorio para Windows y macOS desarrollado con Go y MyGo. Reúne la música de Spotify, NetEase Cloud Music y QQ Music con las canciones que guardas en tu ordenador o en la nube.

![Vista de reproducción de Sonora, letras en el escritorio y biblioteca en la nube](docs/screenshots/sonora-showcase.png)

## Busca una canción y crea tu propia lista

Escribe el nombre de una canción o de un artista y cambia de pestaña para consultar los resultados de Spotify, NetEase y QQ Music sin repetir la búsqueda. Para añadir una lista de NetEase o QQ Music, pega su enlace o selecciónala desde tu cuenta.

Una lista mixta admite canciones de los tres servicios, archivos locales y pistas de la nube. Sonora detecta duplicados al importar. Si una pista no se puede reproducir desde su fuente original, busca una coincidencia por título y artista en la biblioteca o en otro servicio. El buscador de la lista permanece visible al desplazarte y puedes volver directamente a la canción que está sonando.

![Lista mixta con canciones de varias fuentes](docs/screenshots/hybrid-playlist.png)

## Escucha tu colección local y en la nube

Además de carpetas locales, puedes conectar OneDrive, Google Drive, Baidu Netdisk, Quark Drive, 115 Drive o un servidor WebDAV, incluido un NAS compatible. Selecciona la carpeta que quieres explorar. Al reproducir un archivo de la nube, Sonora lo guarda en la caché local y lee la carátula y las etiquetas que contiene.

## Letras y minirreproductor

El fondo de la vista de reproducción toma sus colores de la carátula. La letra original y su traducción se resaltan al ritmo de la canción. Puedes mostrarlas en un panel dentro de la aplicación, en dos líneas transparentes sobre el escritorio o en una cápsula en el borde superior de la pantalla. La cápsula se puede arrastrar a otro monitor. Las letras de escritorio permiten que los clics lleguen a la ventana de debajo. Si están desfasadas, puedes ajustar la sincronización para esa canción y esa fuente de letras.

El botón de la esquina superior derecha abre el minirreproductor. Elige entre una barra compacta y una tarjeta con la carátula. Hay seis estilos para la barra de progreso.

![Letra original y traducción en la vista de reproducción](docs/screenshots/stage-bilingual.webp)

## Sincroniza tus listas mixtas entre ordenadores

1. [Crea un token personal clásico de GitHub](https://github.com/settings/tokens/new) y selecciona únicamente el permiso `gist`.
2. En el primer ordenador, abre la sección de sincronización de listas mixtas en los ajustes de Sonora, pega el token y guarda los cambios para iniciar la sincronización.
3. Introduce el mismo token en el segundo ordenador. Sonora encuentra el Gist y combina las listas de ambos equipos sin que tengas que copiar su identificador.

## Instalación y compilación

[Descarga la última versión](https://github.com/hfx123456/Sonora/releases/latest). En Windows, ejecuta el instalador o descomprime el ZIP de la edición portátil. En macOS, abre el DMG y arrastra Sonora a Aplicaciones. Puedes buscar actualizaciones desde el apartado de información de la aplicación en los ajustes.

Para compilar en Windows, ejecuta estos comandos de PowerShell desde la raíz del repositorio.

```powershell
$env:CGO_ENABLED = '0'
go test ./internal/...
go build -trimpath -ldflags='-H windowsgui -s -w' -o Sonora.exe .
```

## Créditos y licencia

Sonora se basa en [MySpotify](https://github.com/margbug01/MySpotify) y se distribuye bajo la licencia [AGPL-3.0](LICENSE). Usa [MyGo](https://github.com/egoist/mygo) para la interfaz nativa e incorpora aportaciones de [Lyricify](https://github.com/WXRIW/Lyricify-App) para la búsqueda de letras y los fondos animados. Consulta los [avisos de terceros](THIRD-PARTY-NOTICES.md) para conocer las atribuciones y licencias.
