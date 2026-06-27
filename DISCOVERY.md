# DISCOVERY.md — Mapeo de la API de elcorteingles.es

> Fase 0 del proyecto `eci-cli`. Documenta la superficie real de la API tal y como
> se observó probando el sitio en vivo (`https://www.elcorteingles.es`) el **2026-06-27**.
> Todas las pruebas son `GET` anónimos (sin credenciales) salvo donde se indique.

## TL;DR

| Capacidad            | Estado          | Vía                                                            |
|----------------------|-----------------|---------------------------------------------------------------|
| Búsqueda full-text   | ✅ **Funciona** | `GET /search-nwx/?s=<q>&stype=text_box` (SSR + `__MOONSHINE_STATE__`) |
| Detalle de producto  | ✅ (vía búsqueda)| `GET /search-nwx/?s=<A-id>` — la búsqueda indexa la referencia |
| Detalle de producto  | ❌ (página PDP)  | `/<cat>/<A-id>-<slug>/` → **reto Akamai Bot Manager** (interstitial) |
| Árbol de categorías  | ⚠️ Parcial      | Facetas de categoría embebidas en los resultados de búsqueda  |
| Navegación categoría | ❌              | `/<cat>/<subcat>/` → **reto Akamai** |
| sitemap.xml          | ❌              | `403 Access Denied` (Akamai) |
| Carrito / checkout   | ⚠️ Cookie-auth  | `/purchase/v2/cesta/`, `/api/vuestore/*` — requiere cookies de sesión + pasar Akamai |

**Conclusión de Fase 0:** el camino de lectura pública (búsqueda y detalle de producto
por referencia) **funciona sin credenciales** y devuelve datos completos de producto
(id, nombre, marca, sku, precio, variantes, stock, URL). Se puede avanzar a Fase 1/2.

---

## 1. Arquitectura del front

- **SPA Vue** (nombre interno "vuestore" / estado de hidratación "moonshine").
- Bundles servidos desde `https://cdn.grupoelcorteingles.es/statics/front-msh3-eci-es/assets/javascripts/`
  (chunks con hash tipo `SearchContainer.BasXGn87IN.js`).
- El HTML server-rendered embebe el estado completo de la página en:
  ```js
  window.__MOONSHINE_STATE__ = { ... }   // JSON gigante con productos, facetas, etc.
  ```
- No es Next.js (no hay `__NEXT_DATA__`); es SSR propio + hidratación Vue.

## 2. WAF / protección anti-bot

**Akamai** (`Server: AkamaiGHost`) + **Akamai Bot Manager**.

- `curl` "pelado" (sólo User-Agent) → **403 Forbidden** (374 bytes) en la home.
- Con un set de cabeceras de navegador completo → **200**. Cabeceras necesarias:
  - `User-Agent` de Chrome
  - `Accept: text/html,application/xhtml+xml,...`
  - `Accept-Language: es-ES,es;q=0.9`
  - `Accept-Encoding: gzip, deflate, br` (+ `--compressed`)
  - `Sec-Fetch-Dest: document`, `Sec-Fetch-Mode: navigate`, `Sec-Fetch-Site: none|same-origin`
  - `Upgrade-Insecure-Requests: 1`
- **Cookies de sesión Akamai**: la home setea `_abck`, `bm_sz`, `_bman`. Reutilizar el
  cookie jar entre peticiones mejora la fiabilidad de las rutas siguientes.

### Tipos de reto observados
1. **`bm-verify` interstitial** — página de ~1.2–1.5 KB con `<meta http-equiv="refresh">`
   apuntando a `?bm-verify=...` + `<iframe src="/akam/challenge/interstitial.html">` y un
   POST a `/_sec/verify?provider=interstitial` con un PoW JS trivial (`var j = i + N`).
   Aparece en: PDP, navegación de categorías, `/api/search`, `/search/`.
2. **CCA crypto challenge** ("Challenge Validation") — PoW criptográfico
   (`difficulty: 1500`) servido desde `/sgfm/.../cca_new.html`. Se dispara al enviar
   cabeceras tipo XHR (`X-Requested-With`, `Sec-Fetch-Mode: cors`) sobre una URL de documento.

### Disparadores del reto (importante para el cliente)
- Enviar cabeceras XHR (`X-Requested-With`, `Sec-Fetch-Mode: cors`) en una navegación de
  documento → escala a reto CCA. **El cliente debe usar siempre cabeceras de navegación
  de documento** para las rutas SSR.
- La ruta `/search-nwx/` se sirve **sin reto** de forma fiable con cabeceras de documento
  y reutilizando cookies; las PDP y categorías se retan casi siempre.

### Rate limiting
- No se observó cabecera `Retry-After` ni `429` en las lecturas de búsqueda.
- El CDN de bundles (`cdn.grupoelcorteingles.es`) sí devolvió `403` intermitentes bajo
  ráfagas → conviene espaciar (rate limit por defecto 1 req/s) y reintentar con backoff.

## 3. Endpoints probados

| Método | URL | Resultado |
|--------|-----|-----------|
| GET | `https://www.elcorteingles.es/` | 200 (84 KB) con cabeceras de navegador; 403 sin ellas |
| GET | `/search-nwx/?s=camisa&stype=text_box` | **200** SSR con `__MOONSHINE_STATE__` (≈118 KB) |
| GET | `/search-nwx/?s=A53654609&stype=text_box` | **200** — la búsqueda resuelve por referencia → detalle de producto |
| GET | `/search/?s=camisa` | 200 pero **reto `bm-verify`** |
| GET | `/api/search?q=camisa` | 200 pero **reto `bm-verify`** (no es JSON) |
| GET | `/<cat>/<A-id>-<slug>/` (PDP) | **reto** interstitial/CCA |
| GET | `/<cat>/<subcat>/` (categoría) | **reto** interstitial |
| GET | `/sitemap.xml` | **403 Access Denied** |
| GET | `cdn.grupoelcorteingles.es/.../*.js` | 200 con `Referer` + cabeceras; 403 sin ellas / bajo ráfaga |

### Negociación de contenido
- `Accept: application/json` sobre `/search-nwx/` → **sigue devolviendo HTML**. No hay
  endpoint JSON público de búsqueda; la única vía anónima es parsear el SSR.

## 4. Base de la API interna

Las llamadas XHR del SPA usan la base **`/api/vuestore`** (cliente axios-like
`new Da("/api/vuestore")`). Rutas relevantes detectadas en los bundles:

- `/api/vuestore` — base de las llamadas del SPA (productos, stock, retail-media).
- `/purchase/v2/cesta/` — **carrito** (cesta).
- `/search-nwx/?s=&stype=text_box` — ruta de navegación de búsqueda (SSR).
- `/supermercado/buscar/?stype=text_eci_multi&term=` — buscador del supermercado.

Los paths concretos de `/api/vuestore/*` se construyen dinámicamente con variables en
el JS minificado; las peticiones a esa base requieren cookies de sesión válidas y pasar
Akamai, por lo que **no son fiables de forma anónima**. El camino robusto para lectura es
el SSR de `/search-nwx/`.

## 5. Búsqueda: forma del response

`GET /search-nwx/?s=<query>&stype=text_box` → `text/html` con:

```js
window.__MOONSHINE_STATE__ = { "_internals": {...}, ... /* productos */ }
```

### Extracción
Localizar el marcador `window.__MOONSHINE_STATE__ = ` y hacer **brace-matching** desde
la primera `{` (respetando strings/escapes) hasta la `}` que cierra el objeto. Le sigue
`window.__assetsPath = function(...)`.

### Objeto producto (campos observados)
```jsonc
{
  "image": { "ratio": ..., "sources": { "small": "...", "medium": "...", "big": "...", "zoom": "..." } },
  "id": "A53654609",                       // referencia ECI (patrón ^A\d+)
  "name": "Camisa de hombre de piqué ...",
  "brand": { "name": "Silbon", "slug": "silbon", "value": "39313430056" },
  "sku": "41860357",
  "seller": "...",
  "url": "/moda-hombre/A53654609-azul-marino-pr-camisa-.../",
  "price": {
    "currency": "EUR",
    "o_price": 69.9,                        // precio original
    "f_price": 44.9,                        // precio final (con descuento)
    "discount": 25,                         // descuento absoluto (EUR)
    "discount_percent": 35                  // descuento %
  },
  "variant": {                              // a nivel de talla/variante
    "price": 69.9, "sale_price": 44.9, "discount": 35,
    "price_specification": { "price_currency": "EUR", "price": 69.9, "sale_price": 44.9, ... }
  }
}
```

> Los productos aparecen anidados en varios módulos del estado. **Estrategia de parseo
> robusta:** recorrer el JSON recursivamente y recolectar objetos que tengan a la vez
> `id` (patrón `^A\d+`), `name` y `price` — independiente de la ruta exacta del módulo.

También hay facetas en el estado: `categories` (≈27 ocurrencias) y `filters` → permiten
construir un árbol de categorías parcial a partir de una búsqueda.

## 6. Autenticación

- **No** se encontró un login público con Bearer JWT (a diferencia de mercadona-cli).
- La sesión es **basada en cookies** (cookies de sesión ECI + `_abck`/`bm_sz` de Akamai).
- Endpoints autenticados (`/purchase/v2/cesta/`, `/api/vuestore/*`) requieren esas cookies.
- **Modelo soportado por el CLI:** `import-har` / `import-curl` para extraer las cookies
  de sesión de una exportación de DevTools (igual que el patrón de mercadona-cli, pero con
  cookie en vez de refresh_token JWT).

## 7. Algolia

- Algolia **se usa sólo para Insights/analytics** (eventos click/conversión) y atribución
  de PDP (`algolia_pdp` cookie, `index_name`, `query_id`).
- La **query de búsqueda NO** se sirve por un endpoint Algolia público: no hay app-id/key
  de sólo lectura expuestos en el bundle para consultar índices (a diferencia de Mercadona).
- Por tanto **no aplica** el auto-descubrimiento app-id/key de Algolia; la búsqueda se hace
  contra el SSR de ECI.

## 8. User-Agent y cabeceras recomendadas (réplica del navegador)

```
User-Agent: Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36
Accept: text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,*/*;q=0.8
Accept-Language: es-ES,es;q=0.9,en;q=0.8
Sec-Fetch-Dest: document
Sec-Fetch-Mode: navigate
Sec-Fetch-Site: same-origin
Upgrade-Insecure-Requests: 1
```

## 9. Implicaciones para el diseño del CLI

1. **`search` / `batch`** → `/search-nwx/` + parseo de `__MOONSHINE_STATE__`. ✅ fiable anónimo.
2. **`product <id>`** → `/search-nwx/?s=<A-id>` (la búsqueda resuelve por referencia).
   La PDP directa está retada por Akamai → se omite la ruta directa.
3. **`categories`** → derivar de las facetas de búsqueda. Navegación completa de categoría
   no fiable anónima → documentado y degradado.
4. **`cart` / auth** → cookie-based vía `import-har`/`import-curl`. Akamai Bot Manager
   implica que los endpoints autenticados **probablemente requieran IP residencial**; las
   lecturas anónimas de catálogo funcionan desde cualquier IP.
5. El cliente HTTP debe: mantener un cookie jar, mandar cabeceras de **documento** (no XHR),
   respetar `Retry-After`, rate-limit 1 req/s, y backoff/reintento ante 403/429.
