// Package web sirve la interfaz gráfica (HTML, CSS y JavaScript) de la
// tienda. La interfaz es un cliente de la API REST: todo lo que muestra lo
// obtiene llamando a los servicios web /api/... con fetch y JSON.
//
// Los archivos de la carpeta static/ se incrustan dentro del ejecutable en
// tiempo de compilación con la directiva //go:embed. Así el servidor es un
// único binario que no depende de archivos externos ni de Node.js.
package web

import (
	"embed"
	"io/fs"
	"net/http"
)

//go:embed static
var archivos embed.FS

// Handler retorna un http.Handler que sirve los archivos estáticos de la
// interfaz (index.html, estilos.css, app.js).
func Handler() http.Handler {
	// fs.Sub "entra" a la carpeta static/ para que index.html se sirva en
	// "/" y no en "/static/index.html". El error solo puede ocurrir si la
	// carpeta no existe, lo que la directiva go:embed ya garantiza al
	// compilar.
	estaticos, err := fs.Sub(archivos, "static")
	if err != nil {
		panic(err)
	}
	return http.FileServerFS(estaticos)
}
