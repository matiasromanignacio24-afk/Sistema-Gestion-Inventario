# Sistema de Gestión de Inventario

Aplicación web del SGI con Go, PostgreSQL y pantallas basadas en los HTML de Stitch.

## Primera configuración local

1. Desde la carpeta raíz, ejecuta `go run ./cmd/setup-db`. El asistente te pedirá la contraseña actual de PostgreSQL y una nueva contraseña para SGI; no las mostrará mientras escribes ni las guardará en el repositorio. Creará `sgi_inventory`, el usuario `sgi_app` y un archivo `.env` local.
2. Ejecuta `go run ./cmd/migrate` para crear las tablas y reglas iniciales.
3. Ejecuta `go run ./cmd/create-admin` para crear el primer administrador. La contraseña se escribe oculta.
4. Ejecuta `go run ./cmd/server` para iniciar la aplicación.

El archivo `.env` está excluido de Git. No pegues sus valores en chats ni los publiques.

Conserva `.env` en tu equipo: la aplicación lo necesita para conectarse a PostgreSQL. Para GitHub se incluye únicamente `.env.example`, que contiene valores de reemplazo y no credenciales válidas. Si una contraseña aparece en una captura o se comparte por error, ejecuta `go run ./cmd/reset-app-password` desde la carpeta del proyecto; escribe la contraseña actual de PostgreSQL y la nueva contraseña de SGI en los avisos ocultos. El comando actualiza `.env` y quita copias antiguas `.env-reset-*`.

## Direcciones locales

- http://localhost:8080/login
- http://localhost:8080/dashboard
- http://localhost:8080/products
- http://localhost:8080/products/new
- http://localhost:8080/products/1
- http://localhost:8080/categories
- http://localhost:8080/suppliers
- http://localhost:8080/movements
- http://localhost:8080/users
- http://localhost:8080/audit
- http://localhost:8080/reports
- http://localhost:8080/settings

Las pantallas conservan el diseño de Stitch y cargan Tailwind CSS y fuentes remotas, por lo que necesitan conexión a Internet para esos recursos.

## Módulos conectados

- Productos: listado, alta y detalle desde PostgreSQL.
- Categorías y proveedores: listados y formularios de alta.
- Movimientos: entradas, salidas y ajustes actualizan el stock dentro de una transacción y dejan auditoría.
- Dashboard y reportes: indicadores, alertas e historial se calculan con datos reales.
- Usuarios: alta, cambio de rol y activación/desactivación; al desactivar una cuenta se revocan sus sesiones.
- Auditoría: lectura de eventos guardados en PostgreSQL.
- Configuración: actualización de perfil y parámetros generales; invalidación de sesiones activas.

Si olvidaste la contraseña de conexión del usuario `sgi_app`, ejecuta `go run ./cmd/reset-app-password`. Esto actualiza la contraseña de SGI y `.env` sin borrar datos.

Para cambiar por separado la contraseña del administrador de PostgreSQL, ejecuta `go run ./cmd/reset-admin-password`. La escribe oculta, no la guarda en `.env` y luego debes actualizarla en la sesión guardada de HeidiSQL.

## Seguridad y operación

Consulta [docs/operacion-segura.md](docs/operacion-segura.md) para la configuración de producción con HTTPS, copias de seguridad y una restauración de comprobación. En producción se exige `APP_ENV=production` junto con `COOKIE_SECURE=true`; configura HTTPS en el servidor proxy antes de publicar la aplicación.
