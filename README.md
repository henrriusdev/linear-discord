# Linear Discord Bridge

Reescritura en Go de la idea de [screfy/linear-discord-webhook](https://github.com/screfy/linear-discord-webhook), pero pensada para Fly.io y con una UI mínima para generar la URL del webhook.

## Qué hace

- Expone una página simple en `/` para generar la URL del webhook.
- Recibe webhooks de Linear en `POST /api/webhook`.
- Toma la configuración desde la query string.
- Reenvía a Discord los eventos de `Issue` y `Comment`.
- En `Issue` detecta creación y cambios de estado.
- Si defines `linearToken`, enriquece autores y assignees con la API de Linear.

## Cómo funciona

La configuración va embebida en la URL. La app toma estos valores desde la query:

- `webhookId`
- `webhookToken`
- `linearToken`

Ejemplo:

```text
https://tu-app.fly.dev/api/webhook?webhookId=123&webhookToken=abc&linearToken=lin_api_abcdefgh
```

La URL es sensible: contiene el webhook de Discord y el Linear API token. Trátala como un secreto.

## Requisitos

- Go 1.26 o superior.
- Un webhook de Discord.
- Un webhook de Linear.

## Ejecutar local

```bash
go test ./...
go run .
```

Luego abre `http://localhost:3000/` y completa:

- Discord webhook URL
- Linear API token

La UI te devuelve la URL final para pegarla en Linear.

## Fly.io

No necesitas secrets en `fly secrets` para el bridge. La configuración vive en la URL.

```bash
fly auth login
fly launch --name linear-discord-bridge --region mia
fly deploy
```

La app escucha en `0.0.0.0:3000` y expone `GET /healthz`.

## Linear

1. Crea o edita un webhook en Linear.
2. Pega el Discord webhook URL y el Linear API token en la UI de esta app.
3. Copia la URL generada y úsala como webhook endpoint en Linear.
4. Activa al menos `Issue` y `Comment`.

## Discord

1. En el canal destino, crea un incoming webhook.
2. Copia la URL completa y pégala en la UI.

## Flujo

```mermaid
flowchart LR
  A[Linear issue, status change or comment] --> B[Webhook request]
  B --> C[Go bridge on Fly.io]
  C --> D[Read config from URL query]
  D --> E[Render Discord embed]
  E --> F[Discord incoming webhook]
  F --> G[Channel message]
```

## Endpoints

- `GET /` UI mínima
- `GET /healthz` healthcheck
- `POST /api/webhook` webhook principal
- `POST /webhooks/linear` alias de compatibilidad

## Diferencias frente al repo de referencia

- En vez de Vercel serverless, esto corre como un servicio Go simple.
- La UI genera la URL final en el navegador.
- El endpoint principal es `POST /api/webhook`.
- No usa secrets de entorno para configurar el bridge.
