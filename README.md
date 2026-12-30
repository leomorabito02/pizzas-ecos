# Pizzas ECOS (v3)

Sistema web de gestión de ventas, donaciones, entregas y estadísticas para campañas solidarias de **ECOS de Esperanza**.

## Tabla de Contenidos

1. [Descripción General](#descripción-general)
2. [Arquitectura](#arquitectura)
3. [Stack Tecnológico](#stack-tecnológico)
4. [Estructura del Proyecto](#estructura-del-proyecto)
5. [Funcionalidades Principales](#funcionalidades-principales)
6. [Seguridad y Confiabilidad](#seguridad-y-confiabilidad)
7. [Modelo de Datos (PostgreSQL)](#modelo-de-datos-postgresql)
8. [Endpoints API (`/api/v1`)](#endpoints-api-apiv1)
9. [Variables de Entorno](#variables-de-entorno)
10. [Desarrollo Local](#desarrollo-local)
11. [Testing y Análisis Estático](#testing-y-análisis-estático)
12. [CI/CD y Deployment](#cicd-y-deployment)
13. [Contacto](#contacto)

---

## Descripción General

**Pizzas ECOS** permite administrar campañas de venta de pizzas y donaciones de principio a fin:

- Registro rápido de ventas en formato POS (productos simples y combos) con precios autoritativos calculados en backend.
- Panel personal por vendedor (**Mis Ventas**) con edición aislada por propietario y bloqueo optimista (`version`).
- Tablero de **Entregas** con búsqueda instantánea, filtros por estado/tipo y actualización rápida en un toque.
- Registro y seguimiento de **Donaciones** (anónimas o con datos del donante).
- **Estadísticas Generales** en tiempo real con desglose de productos individuales, combos, recaudación por medio de pago y deudores.
- **Panel de Administración** con control de roles (`admin` y `superadmin`), toggles operativos en vivo (apertura/cierre de ventas, edición y donaciones), auditoría inmutable y configuración de evento/mensajes de WhatsApp.
- Interfaz responsive mobile-first con soporte de tema claro/oscuro.

---

## Arquitectura

```text
+-------------------------------------------------------------------+
|                             USUARIO                               |
+-------------------------------------------------------------------+
                                  |
                               HTTPS
                                  v
+-------------------------------------------------------------------+
|                  FRONTEND (Netlify - Static ESM)                  |
|  - HTML5 + CSS3 (design tokens, dark/light theme)                 |
|  - Vanilla JavaScript (ES Modules, sin frameworks)                |
|  - HttpClient con reintentos, caché TTL, abort y CSRF header      |
+-------------------------------------------------------------------+
                                  |
                        HTTPS / JSON (/api/v1)
                                  v
+-------------------------------------------------------------------+
|               BACKEND API (Google Cloud Run - Go)                 |
|  - Go 1.25 (net/http ServeMux)                                    |
|  - Clean Architecture en backend/internal/*                       |
|  - Cookies HttpOnly SameSite=Lax + Double-Submit CSRF + RBAC      |
|  - Cifrado de campos PII (AES-256-GCM + HMAC-SHA256)              |
|  - Idempotencia (X-Idempotency-Key), Rate Limiting y Gzip         |
+-------------------------------------------------------------------+
                                  |
                           PostgreSQL (TLS)
                                  v
+-------------------------------------------------------------------+
|                 BASE DE DATOS (Neon PostgreSQL)                   |
|  - PostgreSQL serverless compatible con PgBouncer                 |
|  - Instancias separadas para QA y Producción                      |
+-------------------------------------------------------------------+
```

### Cadena de Middleware HTTP (Backend)

De capa externa a interna:

1. `RecoveryMiddleware` (captura de panics sin exponer trazas)
2. `RequestIDMiddleware` (`X-Request-ID`)
3. `SecurityHeadersMiddleware` (`X-Content-Type-Options`, `X-Frame-Options`, etc.)
4. `CORSMiddleware` (allowlist estricta por origen)
5. `LoggingMiddleware` (logs estructurados con IP real vía `TRUSTED_PROXIES`)
6. `GzipMiddleware` (compresión condicional por `Accept-Encoding`)
7. `RateLimiter` (límite global por IP y límite estricto en login)
8. `BodyLimitMiddleware` (límite de tamaño de payload)
9. Router `http.ServeMux` con `AuthMiddleware`, `OptionalAuthMiddleware`, `ActiveUserMiddleware`, `RequireRole` e `IdempotencyMiddleware` por ruta.

---

## Stack Tecnológico

### Frontend
| Tecnología | Propósito |
| --- | --- |
| HTML5 + CSS3 | Estructura semántica, diseño responsive y tokens de tema |
| Vanilla JavaScript (ESM) | Lógica de aplicación modular sin dependencias en runtime |
| Fetch API + AbortController | Comunicación HTTP, cancelación y reintentos con backoff |
| Jest 29 + jsdom | Pruebas unitarias y de integración de interfaz |

### Backend
| Tecnología | Propósito |
| --- | --- |
| Go 1.25 (`net/http`) | Servidor HTTP y enrutamiento por método/patrón |
| `database/sql` + `github.com/lib/pq` | Acceso a PostgreSQL (`binary_parameters=yes` para PgBouncer) |
| `github.com/golang-jwt/jwt/v4` | Firma y verificación de tokens JWT (HS256) |
| `golang.org/x/crypto` (`bcrypt`) | Hashing seguro de contraseñas |
| `github.com/DATA-DOG/go-sqlmock` | Mocks SQL para pruebas unitarias de repositorios |

### Infraestructura y Calidad
| Tecnología | Propósito |
| --- | --- |
| Docker / Docker Compose | Empaquetado del backend y entorno local de SonarQube |
| Google Cloud Run | Hosting serverless del backend (QA y Producción) |
| Neon PostgreSQL | Base de datos relacional serverless (QA y Producción) |
| Netlify | Hosting estático del frontend (QA y Producción) |
| GitHub Actions | Pipeline de CI/CD multi-ambiente |
| `go vet` / `golangci-lint` / SonarQube | Análisis estático de código y cobertura |

---

## Estructura del Proyecto

```text
pizzas-ecos/
├── .github/workflows/
│   └── deploy-multi-env.yml       # Pipeline CI/CD (tests, lint, build, QA, E2E, Prod)
├── backend/
│   ├── main.go                    # Bootstrap, DI y graceful shutdown
│   ├── migrate_encrypt.go         # Utilidad de migración de cifrado PII
│   ├── schema_neon.sql            # Esquema completo de PostgreSQL
│   ├── migrations/                # Migraciones SQL incrementales
│   ├── Dockerfile                 # Build multi-stage del binario Go
│   ├── go.mod / go.sum            # Módulo Go 1.25 y dependencias
│   ├── sonar-project.properties   # Configuración SonarQube backend (v3.0.0)
│   └── internal/
│       ├── config/                # Carga y validación fail-fast de entorno + InitDB
│       ├── controller/            # Handlers HTTP, decodeJSONStrict, AuditRecorder
│       ├── domain/                # Entidades, DTOs y errores de dominio
│       ├── logger/                # Logging estructurado JSON
│       ├── middleware/            # Auth, CSRF, RBAC, CORS, RateLimit, Idempotency, Gzip
│       ├── repository/            # Repositorios PostgreSQL + TxManager + tests sqlmock
│       ├── router/                # Registro de rutas /api/v1 y composición de middleware
│       ├── sanitizer/             # Normalización y sanitización de texto/enums
│       ├── security/              # CryptoService (AES-256-GCM + HMAC), JWT y bcrypt
│       ├── service/               # Lógica de negocio, CatalogCache y transacciones
│       └── validator/             # Validación y sanitización de payloads
├── frontend/
│   ├── index.html                 # Nueva Venta (POS)
│   ├── donacion.html              # Nueva Donación
│   ├── mis-ventas.html            # Panel personal del vendedor y edición
│   ├── estadisticas.html          # Resumen general, vendedores, ventas y donaciones
│   ├── entregas.html              # Gestión rápida de cobro y entrega
│   ├── login.html                 # Acceso administrativo
│   ├── admin.html                 # Panel de administración y auditoría
│   ├── 404.html                   # Página de error con redirección automática
│   ├── manifest.json              # Metadatos PWA
│   ├── package.json               # Scripts y configuración Jest (v3.0.0)
│   ├── server.py                  # Servidor HTTP local para desarrollo
│   ├── sonar-project.properties   # Configuración SonarQube frontend (v3.0.0)
│   ├── css/                       # Hojas de estilo y tokens de diseño
│   └── js/
│       ├── api/endpoints.js       # Repositorios REST tipados por dominio
│       ├── core/                  # HttpClient, AuthService, Storage, DOM, Validators, WhatsApp, Theme
│       ├── pages/                 # Controladores de cada página HTML
│       ├── ui/                    # Feedback (toasts), Skeletons, VendorPicker, SaleEditModal
│       └── __tests__/             # Suites Jest (unitarias y de páginas en jsdom)
├── docker-compose.yml             # Contenedor local del backend
├── docker-compose.sonar.yml       # Contenedor local de SonarQube LTS Community
├── build.sh                       # Inyección de origen de backend para Netlify
├── Makefile                       # Comandos de desarrollo, build y testing
├── test-endpoints.js              # Suite E2E contra ambiente QA
└── netlify.toml                   # Configuración y headers de Netlify
```

---

## Funcionalidades Principales

1. **Nueva Venta (`index.html`)**: selector persistente de vendedor, catálogo táctil en grilla, autocompletado de clientes por vendedor, borrador local del carrito, generación de mensaje de confirmación por WhatsApp y cancelación rápida post-creación.
2. **Donaciones (`donacion.html`)**: carga de aportes monetarios (anónimos o identificados) con comprobante por WhatsApp.
3. **Mis Ventas (`mis-ventas.html`)**: métricas del vendedor activo, desglose de productos e ítems individuales, lista de deudores con acceso directo a edición y tabla paginada filtrable.
4. **Ventas Generales (`estadisticas.html`)**: resumen consolidado de ventas y donaciones, ranking ordenable por vendedor, listado paginado de todas las ventas y pestaña de donaciones.
5. **Entregas (`entregas.html`)**: búsqueda normalizada (sin acentos) por cliente, vendedor, teléfono o `#ID`, filtros por estado/tipo de entrega y acciones rápidas de cobro y entrega.
6. **Administración (`admin.html`)**: CRUD de productos (simples y combos con componentes), vendedores, donaciones, usuarios (`superadmin`), visor de logs de auditoría (`superadmin`), toggles de cierre operativo en tiempo real, configuración de fecha/lugar de entrega y limpieza de datos operativos (`superadmin`).

---

## Seguridad y Confiabilidad

- **Autenticación y CSRF**: sesión basada en cookies `HttpOnly` + `SameSite=Lax` (sin almacenar JWT en `localStorage`/`sessionStorage`) y protección **Double-Submit Cookie CSRF** en métodos mutables (`POST`, `PUT`, `PATCH`, `DELETE`).
- **Autorización (RBAC) y Revocación Inmediata**: roles `admin` y `superadmin` verificados por ruta junto a `ActiveUserMiddleware` para revocar acceso inmediato a cuentas desactivadas. Protección contra auto-desactivación o eliminación del último `superadmin` activo.
- **Cifrado de PII**: nombres y teléfonos de clientes, nombres de vendedores, donantes y nombres de usuario se cifran con **AES-256-GCM** y se indexan para búsqueda exacta mediante **HMAC-SHA256**.
- **Integridad de Ventas**: precios calculados en backend desde productos activos, transacciones ACID vía `TxManager`, idempotencia persistente con `X-Idempotency-Key` y control de concurrencia optimista mediante columna `version` (`409 Conflict`).
- **Validación Estricta**: decodificación JSON con `DisallowUnknownFields()`, sanitización de entradas y prevención de XSS en frontend mediante construcción DOM segura sin `innerHTML`.

---

## Modelo de Datos (PostgreSQL)

Definido en [backend/schema_neon.sql](backend/schema_neon.sql):

| Tabla | Descripción |
| --- | --- |
| `usuarios` | Credenciales (`username` cifrado, `username_hash`, `password_hash` bcrypt), `rol`, `activo`, `last_login_at` |
| `vendedores` | Catálogo de vendedores (`nombre` cifrado y `nombre_hash`) |
| `clientes` | Clientes aislados por `vendedor_id` con `nombre`/`telefono` cifrados y hashes HMAC |
| `productos` | Catálogo de pizzas y combos (`tipo_pizza`, `descripcion`, `precio`, `activo`, `es_combo`) |
| `combo_productos` | Relación de componentes y cantidades de cada combo |
| `ventas` | Cabecera de venta (`cliente_id`, `vendedor_id`, `total`, `payment_method`, `estado`, `tipo_entrega`, `version`) |
| `detalle_ventas` | Ítems de cada venta (`venta_id`, `producto_id`, `cantidad`, `precio_unitario`, `subtotal`) |
| `donaciones` | Aportes monetarios (`nombre`, `telefono`, `monto`, `payment_method`, `estado`) |
| `configuracion` | Clave-valor para fecha de entrega, lugar de retiro, toggles operativos y mensaje de cierre |
| `idempotency_keys` | Respuestas cacheadas por `(key, endpoint)` para evitar duplicados en reintentos móviles |
| `audit_logs` | Registro inmutable de acciones administrativas y de autenticación (`JSONB` detalles, IP, User-Agent) |

---

## Endpoints API (`/api/v1`)

### Salud y Sesión
- `GET /api/v1/health` — Liveness probe.
- `GET /api/v1/health/ready` — Readiness probe (ping a PostgreSQL).
- `POST /api/v1/auth/login` — Inicio de sesión (rate limit estricto, emite cookies `auth_token` y `csrf_token`).
- `GET /api/v1/auth/me` — Usuario autenticado actual.
- `POST /api/v1/auth/logout` — Cierre de sesión y limpieza de cookies.

### Operación Pública
- `GET /api/v1/data` — Datos iniciales (vendedores, clientes por vendedor, productos activos y configuración).
- `GET /api/v1/config` — Configuración del evento y estado de toggles.
- `GET /api/v1/productos` — Listado de productos activos (con componentes de combos).
- `GET /api/v1/vendedores` — Listado de vendedores.
- `POST /api/v1/ventas` — Crear venta (soporta `X-Idempotency-Key`).
- `PUT /api/v1/ventas/{id}` — Actualizar venta (con validación opcional de `vendedor_id` y `version`).
- `GET /api/v1/ventas/estadisticas` — Resumen global, métricas por vendedor y ventas recientes.
- `GET /api/v1/ventas/todas` — Listado paginado y filtrable de ventas.
- `GET /api/v1/ventas/entregas` — Tablero filtrado de entregas y contadores.
- `GET /api/v1/ventas/vendedor` — Dashboard y ventas del vendedor (`vendedor_id`).
- `GET /api/v1/ventas/{id}` — Detalle de una venta.
- `POST /api/v1/donaciones` — Registrar donación (soporta `X-Idempotency-Key`).
- `GET /api/v1/donaciones` — Listar donaciones paginadas.

### Administración (`admin` y `superadmin`)
- `POST /api/v1/productos`, `PUT /api/v1/productos/{id}`, `DELETE /api/v1/productos/{id}`
- `POST /api/v1/vendedores`, `PUT /api/v1/vendedores/{id}`, `DELETE /api/v1/vendedores/{id}`
- `DELETE /api/v1/donaciones/{id}`
- `PUT /api/v1/config`

### Superadministración (`superadmin`)
- `GET /api/v1/usuarios`, `POST /api/v1/usuarios`, `PUT /api/v1/usuarios/{id}`, `PUT /api/v1/usuarios/{id}/estado`, `DELETE /api/v1/usuarios/{id}`
- `GET /api/v1/audit-logs` — Consulta paginada y filtrable de auditoría.
- `POST /api/v1/limpiar-base-datos` — Reinicio de datos operativos conservando usuarios.

---

## Variables de Entorno

Plantilla de referencia en [backend/.env.example](backend/.env.example):

| Variable | Requerida | Descripción |
| --- | --- | --- |
| `DATABASE_URL` | Sí | Connection string de PostgreSQL (Neon) |
| `JWT_SECRET` | Sí | Secreto para firmar JWT (mínimo 16 caracteres; no usar valor por defecto en producción) |
| `ENCRYPTION_KEY` | Sí | Clave hexadecimal de 64 caracteres (32 bytes) para AES-256-GCM (`openssl rand -hex 32`) |
| `HMAC_KEY` | Sí | Clave hexadecimal de 64 caracteres (32 bytes) para HMAC-SHA256 (`openssl rand -hex 32`) |
| `CORS_ALLOWED_ORIGINS` | Sí en prod | Lista separada por comas de orígenes permitidos |
| `TRUSTED_PROXIES` | No | IPs o CIDRs confiables para `X-Forwarded-For` |
| `PORT` | No | Puerto HTTP del backend (default: `8080`) |
| `GO_ENV` / `ENV` | No | Ambiente de ejecución (`development`, `qa`, `production`) |
| `DEBUG` | No | Habilita logs de depuración (`false` por defecto) |

---

## Desarrollo Local

### Requisitos
- Go 1.25+
- Node.js 22+ y npm
- Docker y Docker Compose (opcional, para contenedor backend o SonarQube local)
- Python 3 (para `frontend/server.py`)

### Ejecutar Backend
```bash
cp backend/.env.example backend/.env
# Completar variables en backend/.env
make backend-run
# o con Docker:
make docker-up
```

### Ejecutar Frontend
```bash
cd frontend
npm install
npm run serve
# Disponible en http://localhost:5000
```

---

## Testing y Análisis Estático

### Pruebas Unitarias y Linting
```bash
# Backend: vet, golangci-lint y tests con cobertura (incluye mocks SQL)
cd backend
go vet ./...
golangci-lint run ./...
go test ./... -v -covermode=atomic -coverprofile=coverage.out
go tool cover -func=coverage.out

# Frontend: tests Jest + jsdom con cobertura
cd frontend
npm run test:coverage
```

### SonarQube Local
```bash
# Levantar instancia local en http://localhost:9000
docker compose -f docker-compose.sonar.yml up -d

# Ejecutar análisis (con token generado en SonarQube)
cd backend && sonar-scanner -Dsonar.host.url=http://localhost:9000 -Dsonar.login="$SONAR_TOKEN"
cd frontend && sonar-scanner -Dsonar.host.url=http://localhost:9000 -Dsonar.login="$SONAR_TOKEN"
```

---

## CI/CD y Deployment

Definido en [.github/workflows/deploy-multi-env.yml](.github/workflows/deploy-multi-env.yml) para pushes a `develop` y `main`:

1. **`test-frontend`**: instala dependencias, corre Jest con cobertura, publica resultados JUnit/Codecov y ejecuta `SonarSource/sonarqube-scan-action@v5` (si existen `SONAR_TOKEN` y `SONAR_HOST_URL`).
2. **`test-backend`**: ejecuta `go vet ./...`, `golangci/golangci-lint-action@v9`, `go test ./...` con cobertura y escaneo opcional de SonarQube.
3. **`build-and-push`**: construye la imagen Docker `linux/amd64` del backend y la publica en Docker Hub con el SHA del commit.
4. **`deploy-qa`**: despliega backend en Cloud Run (`pizzas-ecos-backend-qa`) y frontend en Netlify QA ejecutando `build.sh` con la URL resultante.
5. **`test-e2e`**: ejecuta `node test-endpoints.js` contra QA.
6. **`deploy-prod`** (solo rama `main`): despliega backend en Cloud Run (`pizzas-ecos-backend-prod`) y frontend en Netlify Producción tras pasar E2E.

### Ambientes
- **Local**: Frontend `http://localhost:5000` | Backend `http://localhost:8080`
- **QA**: `https://qa-ecos-ventas-pizzas.netlify.app` -> Cloud Run `pizzas-ecos-backend-qa`
- **Producción**: `https://ecos-ventas-pizzas.netlify.app` -> Cloud Run `pizzas-ecos-backend-prod`

---

## Contacto

- **Organización**: ECOS de Esperanza ([@ecos.jovenesfybp](https://www.instagram.com/ecos.jovenesfybp/))
- **Autor**: Leonardo Morabito ([GitHub](https://github.com/leomorabito02))
- **Versión**: `3.0.0`
