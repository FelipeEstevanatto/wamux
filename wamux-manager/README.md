<h1 align="center">WaMux Manager</h1>

<div align="center">

[![React](https://img.shields.io/badge/React-19-61DAFB?logo=react)](https://react.dev/)
[![TypeScript](https://img.shields.io/badge/TypeScript-6-3178C6?logo=typescript)](https://www.typescriptlang.org/)
[![Vite](https://img.shields.io/badge/Vite-8-646CFF?logo=vite)](https://vitejs.dev/)

</div>

> Web panel for [WaMux](https://github.com/felipeestevanatto/wamux).

## About

Web interface for managing WhatsApp instances through the WaMux API
(instance management, QR code / pairing, messaging, webhooks, a system
dashboard and an API tester).

The source lives here and is built by the backend image (`oven/bun` stage) or
locally with `make manager-build`, which syncs the build into `manager/dist`.

## Features

- **Instance management** — create, connect, disconnect, delete
- **QR code / pairing** — QR and pairing-code authentication
- **Per-instance overview** — profile picture, contacts, chats, messages, device
- **Proxy settings** — set / test / reconnect / remove per instance
- **Messaging** — text, media, buttons, lists, carousels, events, products
- **Messages screen** — per-instance conversation list (contacts/groups/channels)
  and thread read back from stored history (`/chat/chats`, `/chat/history`),
  send text and media, start a new conversation, live updates over `/ws`
- **Webhooks** — per-instance webhook configuration and event selection
- **Dashboard** — instances, messages, contacts and host metrics
- **Events screen** — live event feed over `/ws`, filtered by instance and type
- **Cloud API (WABA)** — credentials, Embedded Signup and Meta templates per instance
- **Two languages** — Portuguese and English, switchable in the header
- **API tester** — reads the live Swagger spec
- **About** — the admin-visible "uses WaMux" notice (license 1.b)

## Quick start

> The production build (`tsc -b && vite build`) needs **Node.js ≥ 20** (Node 26
> is tested); the bundler fails on older Node. The Docker image builds it with
> bun, so this only affects local builds.

```bash
# Install (pnpm, bun or npm)
pnpm install        # or: bun install / npm install

# Development (Vite dev server)
pnpm dev            # http://localhost:5174

# Production build
pnpm build          # -> dist/
```

`make manager-build` from the repository root builds and copies `dist/` into
`manager/dist/`.

## Authentication

1. Enter the **API URL** (e.g. `http://localhost:8080`)
2. Enter your **GLOBAL_API_KEY** from the `.env`
3. Credentials are stored in the browser's `localStorage`

No license activation is involved.

## Project structure

```
src/
├── pages/               # Home, Login, Dashboard, Instances, InstanceSettings,
│                        # Messages, Events, ApiTester, About, Terms, Privacy
├── components/
│   ├── base/            # Layout, Header, Sidebar, CommandPalette, ErrorBoundary
│   ├── dashboard/       # Dashboard cards, charts, instance logs
│   ├── instances/       # Instance cards, QR code, Cloud settings, create/send/test modals
│   ├── messages/        # Thread search, media viewer, new chat dialog
│   └── ui/              # Local Radix + Tailwind primitives
├── constants/           # Branding and navigation
├── i18n/                # Translations: shell strings in translations.ts, one
│                        # namespace per page in namespaces/ (loaded with the page)
├── lib/queryClient.ts   # TanStack Query cache (server state)
├── services/api/        # Axios client + instances/messages/server APIs
├── store/               # Zustand stores (auth, connection status)
├── hooks/               # useInstances, useInstanceEvents, useServerStats, ...
├── utils/               # Pure helpers (thread merge, unread, edits...), unit-tested
└── types/               # TypeScript interfaces
```

Every page is code-split, including Home and Login. A page's translations live
in `src/i18n/namespaces/<page>.ts`, and a file that uses them must
`import '@/i18n/namespaces/<page>'`; `src/i18n/namespaces.test.ts` fails if one
forgets.

## Technology stack

| Component | Technology |
|-----------|-----------|
| Framework | React 19 |
| Language | TypeScript 6 |
| Build | Vite 8 |
| Styling | Tailwind CSS 4 |
| UI components | Radix UI + Tailwind v4 (local primitives) |
| Server state | TanStack Query |
| Client state | Zustand |
| HTTP | Axios |
| Forms | React Hook Form + Zod |
| Routing | React Router 7 |
| Icons | Lucide React |
| Notifications | Sonner |

## Integration with the API

- **REST** — every request carries the `apikey` header (global key for admin
  routes, the instance token for instance-scoped ones)
- **WebSocket** — real-time events: the panel trades its key for a short-lived
  ticket (`POST /ws/ticket`) and opens `/ws?ticket=<ticket>&instanceId=<id>`, so
  the key never appears in a URL

## License

Apache License 2.0. See `LICENSE`, `NOTICE` and `TRADEMARKS.md` in the
repository root.

© 2026 WaMux
