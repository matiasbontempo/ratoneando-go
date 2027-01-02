# ratoneando-go

<img alt="Ratoneando Logo" src="https://ratoneando.ar/assets/ratoneando.705c1d01.png" width="100" height="100" />

API de comparación de precios de supermercados utilizada en [https://ratoneando.ar](https://ratoneando.ar) 🐀

## Motivación

Este proyecto fué creado originalmente en Node.js y Fastify, pero decidí reescribirlo en Go para usarlo como una oportunidad de aprendizaje. Por este motivo, [la calidad del código puede no ser la mejor](https://i.kym-cdn.com/photos/images/newsfeed/001/330/845/f24.jpg).

A pesar de eso, el rendimiento de la API es significativamente mejor que la versión en Node.js.

![screenshot](https://utfs.io/f/1b808c20-f370-483f-880f-0459977352ca-1nq2cb.png)
🟡 Node
🔴 Go

## Pre-requisitos

- [Go](https://golang.org/dl/)
- [Redis](https://redis.io/download)
- [Air](https://github.com/air-verse/air) (Opcional)

## Instalación

```bash
git clone git@github.com:matiasbontempo/ratoneando-go.git
cd ratoneando-go
go mod download
```

Si querés usar Air para una mejor experiencia de desarrollo:

```bash
go install github.com/air-verse/air@latest
air init
```

## Configuración

```bash
cp .env.example .env
```

## Ejecución

```bash
go run main.go
```

Si estás usando Air:

```bash
air
```

## Estrucutra del proyecto

- **main.go**: Punto de entrada de la aplicación
- **/config**: Expone las variables de entorno
- **/controllers**: Controladores de la aplicación
- **/cores**: Núcleos de scraping reutilizables
- **/middlewares**: Middlewares para GIN
- **/products**: Modelos y utilidades de productos
- **/routes**: Rutas de la API
- **/scrapers**: Scrapers de los distintos supermercados
- **/units**: Utilidades para el procesamiento de unidades
- **/utils**: Utilidades generales

## Tests

```bash
go test ./...
```

## Herramientas

Las tiendas VTEX se consultan sin claves. Esta herramienta busca un producto en cada una y muestra qué devolvió.

```bash
go run ./cmd/verify_stores yerba 1kg
go run ./cmd/verify_stores -country co arroz
```

## Países

Sin `country`, la API responde por Argentina. Con `country=co`, por Colombia; con `country=cl`, por Chile; con `country=uy`, por Uruguay.

Cada país es un archivo en **/scrapers** (ver `colombia.go`) con sus tiendas y lo que escriben distinto, sumado a la lista de `countries.go`. Sus tiendas llevan el código adelante (`co-jumbo`), para que el historial y la caché no se mezclen entre países. Las que no usan VTEX y ya traen los productos en su página de búsqueda se leen con `html.Cards` (ver `chile.go` y `uruguay.go`).

España (`country=es`) está en beta opt-in. Ver [configuración, cobertura y límites](docs/spain.md).

Las tiendas de `Optional` están apagadas. Se prenden con la variable `EXTRA_STORES`, separadas por comas: `EXTRA_STORES=co-olimpica,co-mercacentro`. Vacía o sin cargar, no se les pide nada. La web muestra las que devuelve `/stores?country=co`.

## Contribuir

Si te interesa dar una mano, consultá la [Guía de Contribución](CONTRIBUTING.md) y el [Código de Conducta](CODE_OF_CONDUCT.md).

## Licencia

Este proyecto está licenciado bajo la Licencia MIT. Revisá la [licencia](LICENSE) para más información.
