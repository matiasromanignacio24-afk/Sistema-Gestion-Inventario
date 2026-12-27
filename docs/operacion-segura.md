# Seguridad y operación

## Acceso y protección de solicitudes

- Las contraseñas de usuarios se guardan con Argon2id. La cookie de sesión es `HttpOnly`, usa `SameSite=Lax`, vence a las 12 horas y se invalida al cerrar sesión.
- Toda solicitud que cambie datos debe venir del mismo origen que la aplicación. El servidor valida `Origin` (o `Referer` si no viene `Origin`) y rechaza solicitudes marcadas como `cross-site`.
- El registro de auditoría está limitado a administradores en el servidor. Las vistas y permisos del navegador no reemplazan esta comprobación.
- Los intentos de inicio de sesión se limitan por IP: cinco fallos bloquean nuevos intentos durante 15 minutos. El contador vive en memoria, así que se reinicia al reiniciar el proceso; en una instalación con varias instancias se debe mover a un almacén compartido antes de escalar.
- Las respuestas incluyen protecciones contra encuadre, detección de contenido y envío de referencias a otros sitios.

## HTTPS antes de publicar

No publiques el servicio directamente por HTTP. Termina HTTPS en un proxy confiable (por ejemplo, Caddy o nginx), limita el acceso al puerto interno de Go y configura en el `.env` de producción:

```dotenv
APP_ENV=production
COOKIE_SECURE=true
APP_ADDR=127.0.0.1:8080
```

El programa se niega a iniciar con `APP_ENV=production` si `COOKIE_SECURE` no está activado. El proxy debe conservar el host público en las solicitudes y enviar `X-Forwarded-Proto: https`. No reenvíes ese encabezado desde clientes externos: solo el proxy debe poder establecerlo. Usa una URL de PostgreSQL con TLS cuando la base de datos esté en otro equipo.

## Copia diaria en Windows

Instala las herramientas de línea de PostgreSQL y ejecuta desde PowerShell. `pg_dump` pedirá la contraseña de `sgi_app`; no la pongas en el comando ni la guardes en un script.

```powershell
$fecha = Get-Date -Format 'yyyyMMdd-HHmmss'
pg_dump -h localhost -U sgi_app -F c -f ".\sgi_inventory-$fecha.dump" sgi_inventory
```

Programa ese comando una vez al día en el Programador de tareas de Windows. Guarda las copias en una ubicación distinta del equipo o disco que contiene PostgreSQL, limita quién puede leerlas y conserva varias fechas. Verifica que el proceso termine con código 0 y que el archivo tenga tamaño mayor que cero. Una copia en el mismo disco no protege frente a la pérdida de ese disco.

## Comprobar una restauración

Haz la comprobación en una base separada para conservar intacta la base de trabajo. En PowerShell, usa el nombre del archivo de copia que corresponda:

```powershell
createdb -h localhost -U postgres -O sgi_app sgi_inventory_restore
pg_restore -h localhost -U sgi_app -d sgi_inventory_restore --no-owner ".\sgi_inventory-AAAAmmdd-HHmmss.dump"
```

Después inicia temporalmente la aplicación contra esa base con un `DATABASE_URL` local apuntando a `sgi_inventory_restore` y confirma que puedes iniciar sesión y consultar productos y movimientos. Al terminar la comprobación, cierra la aplicación y elimina solo la base temporal:

```powershell
dropdb -h localhost -U postgres sgi_inventory_restore
```

Repite esta restauración periódicamente y después de cambios relevantes del sistema. Guarda la copia, la configuración necesaria para abrirla y las credenciales por separado; nunca subas `.env` ni contraseñas al repositorio.
