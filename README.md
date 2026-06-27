# eci-cli

> CLI **no oficial** y amigable para agentes para [elcorteingles.es](https://www.elcorteingles.es).
> Inspirado en [mercadona-cli](https://github.com/ivorpad/mercadona-cli).

`eci` busca productos, consulta precios y detalles, y deriva el árbol de categorías
del catálogo de El Corte Inglés desde la línea de comandos — sin credenciales para la
lectura pública. Binario estático único, cero dependencias de runtime, salida JSON
opcional pensada para agentes.

> ⚠️ Proyecto independiente, sin relación ni respaldo de El Corte Inglés. Úsalo de forma
> responsable y respeta los términos del sitio. Pensado para consultas a pequeña escala.

---

## Instalación

### Script (curl)

```sh
curl -fsSL https://raw.githubusercontent.com/Romeraaa/eci-cli/main/install.sh | sh
```

Instala el binario en `~/.local/bin` (o `$ECI_INSTALL_DIR`).

### Go

```sh
go install github.com/Romeraaa/eci-cli/cmd/eci@latest
```

### Releases

Descarga el binario para tu plataforma desde [Releases](https://github.com/Romeraaa/eci-cli/releases)
(linux/macOS/windows, amd64/arm64). También publicado como paquete npm:

```sh
npm install -g eci-cli
```

---

## Comandos

### Lectura pública (sin credenciales)

```sh
eci search <consulta>               # búsqueda full-text de productos
eci search --limit 5 --json <q>     # salida estructurada para agentes
eci batch -f lista.txt              # búsqueda masiva, un término por línea
eci product <id>                    # detalle de producto + precio (referencia, p.ej. A57777552)
eci categories                      # árbol de categorías (facetas)
eci categories --query <q> --json   # categorías derivadas de una búsqueda
eci categories --id <ruta>          # productos de una categoría (limitado, ver Diseño)
```

Ejemplos:

```sh
$ eci search portatil --limit 2
A200843574   Portátil Lenovo IdeaPad Slim 3 15ARP10, Ryzen 7, 16GB, 512GB SSD, 15,3", W11
             LENOVO  ·  588.97 EUR  (antes 749.00, -21%)

A57777552    Portátil ASUS Vivobook 16, Intel Core Ultra 7, 32GB, 1TB SSD, 16", W11
             Asus  ·  899.00 EUR  (antes 1099.00, -18%)

$ eci search camisa --limit 1 --json
{"id":"A53720197","name":"Camisa de hombre de lino Classic fit","brand":"Polo Ralph Lauren","sku":"...","seller":"El Corte Inglés","price":111,"old_price":185,"discount_pct":40,"currency":"EUR"}
```

Fichero de `batch` (admite comentarios `#`):

```
iphone
auriculares bluetooth   # un término por línea
portatil gaming
```

### Autenticación + carrito

```sh
eci import-har --file elcorteingles.es.har   # extrae cookie de sesión de un HAR
eci import-curl --file s.txt                 # extrae cookie/Bearer de un "Copy as cURL"
eci set-refresh <token>                       # guarda token de sesión manualmente
eci whoami                                    # comprueba la sesión
eci cart get --json                           # contenido del carrito
eci cart add <product-id> <qty> --max <eur>   # añadir (con tope de gasto)
eci cart set <product-id> <qty> --max <eur>   # fijar cantidad (con tope de gasto)
```

### Flags comunes

Aceptados en cualquier posición tras el subcomando:

- `--json` — salida JSON (una línea por resultado) a stdout
- `--limit N` — máximo de resultados (por defecto 20)
- `--lang es` — idioma
- `-v, --verbose` — logs de petición a stderr

Convención de salida: resultados a **stdout**, logs/errores a **stderr**, **exit 1** en error.

---

## Autenticación

El Corte Inglés usa **sesiones basadas en cookies** (no Bearer JWT). La credencial
durable es la cabecera `Cookie` capturada de una sesión de navegador autenticada:

1. Inicia sesión en `www.elcorteingles.es` en tu navegador.
2. Abre DevTools → Network, exporta un **HAR** (o haz clic derecho en una petición →
   *Copy as cURL*).
3. Impórtalo:

   ```sh
   eci import-har  --file elcorteingles.es.har
   # o
   eci import-curl --file curl.txt
   ```

Las credenciales se guardan en `~/.eci/config.toml` con permisos `0600`.
Los secretos **nunca** se pasan por flags: sólo variables de entorno o fichero de config.

---

## Configuración

`~/.eci/config.toml` (sobreescribible con `ECI_CONFIG_DIR`):

```toml
[auth]
refresh_token = ""
cookie = ""          # cabecera Cookie de la sesión (rellenada por import-*)

[defaults]
lang = "es"

[limits]
max_eur = 0          # 0 = sin límite; se aplica en cart add/set
```

**Spending guard:** `--max <eur>` en cualquier mutación del carrito, o la variable
`ECI_MAX_EUR`, o `[limits] max_eur`. Falla cerrado (exit 1 + mensaje a stderr) si el
coste de la operación supera el tope. Orden de precedencia: flag → env → config.

Variables de entorno: `ECI_CONFIG_DIR`, `ECI_LANG`, `ECI_MAX_EUR`.

---

## Diseño

Ver [`DISCOVERY.md`](./DISCOVERY.md) para el mapeo completo de la API.

- **Protección anti-bot (Akamai).** El sitio está tras Akamai Bot Manager. El cliente
  imita una navegación de navegador real: User-Agent de Chrome, cabeceras `Sec-Fetch-*`
  de documento, `Accept-Encoding` con gzip/deflate/brotli, y un *cookie jar* persistente
  sembrado desde la home. **No** envía cabeceras tipo XHR en rutas de documento (eso
  dispara un reto criptográfico).

- **Búsqueda vía SSR.** No hay endpoint JSON público de búsqueda. La búsqueda se sirve
  server-side en `/search-nwx/?s=<q>&stype=text_box`; los productos se extraen del blob
  `window.__MOONSHINE_STATE__` embebido (parseo por *brace-matching* + recorrido
  recursivo que recolecta objetos con `price.f_price` + nombre, deduplicados por
  referencia ECI `code_a`).

- **Detalle de producto.** Las páginas PDP están retadas por Akamai, así que `product <id>`
  resuelve el detalle vía la ruta de búsqueda, que indexa la referencia (`/search-nwx/?s=A…`).

- **Sensibilidad por IP (por capas).** Búsqueda y lectura de catálogo funcionan desde
  cualquier IP. Los **endpoints autenticados (carrito/checkout) suelen requerir IP
  residencial** para pasar Akamai; las lecturas anónimas no.

- **Rate limiting.** 1 req/s por defecto entre llamadas, respeto de `Retry-After`, y
  reintento con backoff ante 403/429.

- **Salida estructurada.** `--json` para uso por agentes/programas; logs y errores a
  stderr; exit code 1 en error.

---

## Limitaciones conocidas

- La búsqueda anónima devuelve los productos embebidos en el SSR (~12–24 por término);
  la paginación profunda depende de una API XHR retada por Akamai.
- La navegación de categorías por ruta (`categories --id`) está retada por Akamai; usa
  `categories --query` o `search`.
- Las mutaciones de carrito requieren una sesión válida y, en la práctica, IP residencial.

---

## Desarrollo

```sh
go build ./...
go test ./...
go build -o eci ./cmd/eci
```

## Licencia

MIT. Marcas y contenidos de El Corte Inglés pertenecen a sus titulares.
