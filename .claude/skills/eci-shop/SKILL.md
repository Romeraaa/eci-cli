---
name: eci-shop
description: Buscar productos, precios, detalles y categorías en El Corte Inglés (elcorteingles.es) mediante el CLI `eci`. Úsalo cuando el usuario pregunte por productos, precios, ofertas/descuentos, disponibilidad, comparar artículos, o consultar el catálogo de El Corte Inglés. También para operaciones de carrito si hay sesión importada.
---

# eci-shop — comprar/consultar en El Corte Inglés vía CLI

Usa el binario `eci` (CLI no oficial de elcorteingles.es) para responder preguntas
sobre productos, precios y categorías de El Corte Inglés.

## Localizar / construir el binario

Orden de preferencia para invocar el CLI:

1. `eci` si está en el PATH.
2. Ruta instalada (Windows): `C:\Users\aromera\.local\bin\eci.exe`
   (POSIX: `~/.local/bin/eci`).
3. Si no existe, construir desde el repo:
   ```sh
   cd "<repo>/eci-cli" && go build -o "$HOME/.local/bin/eci" ./cmd/eci
   ```
   En este equipo Go está en `C:\Users\aromera\AppData\Local\Programs\go\bin`
   (añádelo al PATH si `go` no se encuentra). El repo está en
   `C:\Users\aromera\OneDrive - INGENIERIA Y DISEÑO ESTRUCTURAL AVANZADO, S.L\ECI\eci-cli`.

## Regla de oro: usa SIEMPRE `--json`

Para parsear resultados de forma fiable, añade `--json`: emite **una línea JSON por
producto** a stdout. Forma de cada objeto:

```json
{"id":"A55550886","name":"...","brand":"Samsung","sku":"...","seller":"El Corte Inglés",
 "price":519,"old_price":1199,"discount_pct":56,"currency":"EUR"}
```

- `id` = referencia ECI (úsala con `eci product <id>`).
- `price` = precio final; `old_price`/`discount_pct` solo si hay descuento.

## Comandos

```sh
eci search "<consulta>" --limit N --json     # búsqueda full-text
eci product <id> --json                       # detalle por referencia (p.ej. A55550886)
eci batch -f lista.txt --limit N --json       # un término por línea (admite comentarios #)
eci categories --query "<consulta>" --json    # árbol de categorías (facetas)
```

Flags comunes (en cualquier posición tras el subcomando): `--json`, `--limit N`
(def. 20), `--lang es`, `-v` (logs a stderr).

Salida: resultados a **stdout**, logs/errores a **stderr**, **exit 1** en error.

## Cómo responder

1. Ejecuta el comando con `--limit` ajustado a lo que pida el usuario (def. razonable: 5).
2. Parsea las líneas JSON de stdout.
3. Resume en una tabla legible: **nombre · marca · precio (antes/-%) · id**.
4. Para "el más barato / mejor oferta", ordena por `price` o `discount_pct`.
5. Para detalle de un producto concreto, usa `eci product <id> --json`.
6. Si stdout está vacío o exit ≠ 0, díselo al usuario (puede ser sin resultados o un
   bloqueo temporal de la protección anti-bot Akamai; reintentar más tarde suele bastar).

### Ejemplos de intención → comando

- "busca freidoras de aire baratas" → `eci search "freidora aire" --limit 8 --json`,
  ordena por `price` ascendente.
- "¿cuánto cuesta el iPhone 17 Pro?" → `eci search "iphone 17 pro" --limit 3 --json`.
- "compara estos: leche, pañales, café" → `eci batch -f <(printf 'leche\npañales\ncafé\n') --limit 1 --json`.
- "dame el detalle de A55550886" → `eci product A55550886 --json`.

## Carrito (requiere sesión)

Solo si el usuario ha importado credenciales (`eci import-har` / `eci import-curl`):

```sh
eci whoami
eci cart get --json
eci cart add <id> <qty> --max <eur>     # tope de gasto; falla cerrado si se supera
```

El carrito usa sesión por cookies y suele requerir IP residencial (Akamai); si se
bloquea, comunícalo en vez de insistir. El tope de gasto (`--max` / `ECI_MAX_EUR` /
config `[limits] max_eur`) se aplica por operación y **falla cerrado** (exit 1).

## Notas

- La búsqueda anónima devuelve los productos embebidos en el SSR (~12–24 por término).
- Las páginas de detalle (PDP) y la navegación de categorías por ruta están bloqueadas
  por Akamai; por eso `product` resuelve vía búsqueda y `categories` usa facetas.
- Ver `DISCOVERY.md` y `README.md` del repo para el diseño completo.
