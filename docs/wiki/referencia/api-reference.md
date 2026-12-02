# Referência da API

Referência rápida de todos os endpoints do WaMux. A especificação completa, com
corpos e respostas, está no Swagger (`/swagger/index.html` com o servidor no ar,
ou `docs/swagger.json`).

## Autenticação

Cada rota indica a chave que pede:

- **global** — `GLOBAL_API_KEY` no header `apikey`
- **instância** — o token da instância no header `apikey`
- **pública** — nenhuma

```
apikey: SUA-CHAVE-API
```

## Base URL

```
http://localhost:8081
```

As rotas marcadas **WA Web** só existem para instâncias WhatsApp Web
(`WHATSAPP-BAILEYS`); numa instância Cloud API (`WHATSAPP-BUSINESS`) respondem
`422 unsupported_on_channel`. As marcadas **Cloud** só existem no Cloud API.
Veja [Rotas numa instância Cloud](../guias-api/api-cloud.md#routes-on-a-cloud-instance).

---

## Servidor (pública / global)

- `GET /` — Informações básicas (pública)
- `GET /server/ok` — Verificação simples (pública)
- `GET /server/health` — Prontidão em JSON, só contagens (pública)
- `GET /metrics` — Métricas Prometheus (global por padrão; veja `METRICS_AUTH`)
- `GET /server/stats` — Métricas de mensagens e sistema do painel (global)
- `GET /server/audit` — Trilha de auditoria (global)

## Instâncias

**Gerenciamento (global):**
- `POST /instance/create` — Criar instância
- `GET /instance/all` — Listar instâncias
- `GET /instance/inventory` — Inventário resumido das instâncias
- `GET /instance/info/:instanceId` — Detalhes
- `PUT /instance/name/:instanceId` — Renomear
- `DELETE /instance/delete/:instanceId` — Remover
- `GET /instance/overview/:instanceId` — Resumo para o painel (foto, contatos)
- `GET /instance/limits/:instanceId` — Limites da conta (novos chats, bloqueio temporário)
- `POST /instance/forcereconnect/:instanceId` — Forçar reconexão
- `GET /instance/logs/:instanceId` — Logs da instância
- `GET|POST|DELETE /instance/proxy/:instanceId` — Proxy da instância
- `POST /instance/proxy/:instanceId/test` — Testar o proxy
- `POST /instance/proxy/:instanceId/reconnect` — Reconectar pelo proxy

**Operações (instância):**
- `POST /instance/connect` — Conectar e escolher eventos
- `GET /instance/status` — Status, saúde e capacidades do canal
- `GET /instance/qr` — QR Code (WA Web)
- `POST /instance/pair` — Pareamento por código (WA Web)
- `POST /instance/disconnect` — Desconectar
- `POST /instance/reconnect` — Reconectar
- `DELETE /instance/logout` — Logout (WA Web)
- `GET|PUT /instance/:instanceId/advanced-settings` — Configurações avançadas
- `GET|POST|DELETE /instance/hmac` — Chave HMAC de assinatura dos webhooks
- `GET|POST|DELETE /instance/s3` — Armazenamento S3 próprio da instância
- `POST /instance/s3/test` — Testar o S3

[API de Instâncias](../guias-api/api-instances.md)

## Envio (instância)

- `POST /send/text` — Texto
- `POST /send/link` — Link com preview
- `POST /send/media` — Imagem, vídeo, áudio ou documento (JSON com URL ou multipart)
- `POST /send/album` — Álbum de mídias (WA Web)
- `POST /send/sticker` — Sticker
- `POST /send/location` — Localização
- `POST /send/contact` — Contato
- `POST /send/poll` — Enquete (WA Web)
- `POST /send/event` — Evento de calendário (WA Web)
- `POST /send/button` — Botões
- `POST /send/list` — Lista de opções
- `POST /send/carousel` — Carrossel de cartões
- `POST /send/product` — Produto do catálogo
- `POST /send/product-list` — Vários produtos (Cloud)
- `POST /send/catalog` — Catálogo (Cloud)
- `POST /send/contact-request` (alias `/send/request-contact-info`) — Pedir contato (Cloud)
- `POST /send/location-request` — Pedir a localização (Cloud)
- `POST /send/call-button` — Botão que liga para a empresa (Cloud)
- `POST /send/address` — Pedir endereço, só Índia (Cloud)
- `POST /send/template` — Template aprovado (Cloud; `marketingMessages` usa a Marketing Messages API)
- `POST /send/status/text` — Status em texto (WA Web)
- `POST /send/status/media` — Status com mídia (WA Web)
- `GET /send/operations` e `GET /send/operations/:operationId` — Envios com `Idempotency-Key` (quando habilitado)

[API de Mensagens](../guias-api/api-messages.md) ·
[Mensagens Interativas](../guias-api/api-interactive.md)

## Mensagens (instância)

- `POST /message/react` — Reagir (`"remove"` tira a reação)
- `POST /message/markread` — Marcar como lida
- `POST /message/markplayed` — Marcar áudio como reproduzido (WA Web)
- `POST /message/edit` — Editar (WA Web)
- `POST /message/delete` — Apagar para todos (WA Web)
- `POST /message/presence` — Digitando/gravando (WA Web)
- `POST /message/subscribe` — Receber a presença de um contato (WA Web)
- `POST /message/downloadmedia` — Baixar a mídia de uma mensagem (WA Web)
- `POST /message/status` — Status de entrega/leitura (WA Web)
- `GET /polls/:pollMessageId/results` — Votos de uma enquete
- `GET /download/:messageId` — Download por link assinado (pública; o link vem de `/chat/media/:messageId/link`)

## Chats (instância)

**Histórico salvo** (requer `DATABASE_SAVE_MESSAGES`; também no Cloud):
- `GET /chat/history` — Mensagens de uma conversa
- `GET /chat/history/search` — Busca em uma conversa
- `GET /chat/history/capabilities` — O que o histórico suporta
- `GET /chat/chats` — Conversas (nome resolvido em `name`)
- `POST /chat/read` — Marcar até onde a conversa foi lida (não envia nada ao WhatsApp)
- `GET /chat/contacts` — Contatos e grupos conhecidos
- `GET /chat/senders` — Autor → nome de exibição (grupos)
- `GET /chat/media/:messageId` — Anexo armazenado
- `GET /chat/media/:messageId/preview` — Miniatura do anexo
- `POST /chat/media/:messageId/link` — Link de download assinado

**Ações** (WA Web):
- `POST /chat/pin`, `/chat/unpin` — Fixar/desfixar
- `POST /chat/archive`, `/chat/unarchive` — Arquivar/desarquivar
- `POST /chat/mute`, `/chat/unmute` — Silenciar/reativar
- `POST /chat/markunread` — Marcar como não lida
- `POST /chat/ephemeral` — Mensagens temporárias da conversa
- `POST /chat/history-sync` — Pedir mais histórico ao celular
- `POST /chat/lidMapping` — Traduzir LIDs em números

[API de Chats](../guias-api/api-chats.md)

## Usuários (instância)

- `POST /user/info` — Informações (WA Web)
- `POST /user/check` — Número tem WhatsApp? (WA Web)
- `POST /user/avatar` — Foto de perfil (WA Web)
- `POST /user/lid` — Resolver um LID para o número (WA Web)
- `GET /user/contacts` — Contatos (WA Web)
- `POST /user/savecontact` (alias `POST /user/contacts`) — Salvar contato (WA Web)
- `GET|POST /user/privacy` — Privacidade (WA Web)
- `POST /user/block`, `/user/unblock`, `GET /user/blocklist` — Bloqueios (no Cloud, só quem falou com a empresa nas últimas 24 h)
- `POST /user/profilePicture` — Foto de perfil
- `POST /user/profileName` — Nome (WA Web)
- `POST /user/profileStatus` — Recado (no Cloud, o "about" do perfil comercial)

[API de Usuários](../guias-api/api-user.md)

## Grupos (instância, WA Web)

- `GET /group/list`, `GET /group/myall` — Listar grupos
- `POST /group/create` — Criar
- `POST /group/info` — Informações
- `POST /group/participant` — Adicionar/remover/promover participantes
- `POST /group/photo`, `/group/name`, `/group/description` — Foto, nome, descrição
- `POST /group/settings` — Só admins enviam / editam / aprovam entradas
- `POST /group/invitelink` — Link de convite
- `POST /group/join` — Entrar por link
- `POST /group/leave` — Sair
- `POST /group/requestparticipants` — Pedidos de entrada pendentes
- `POST /group/updaterequestparticipants` — Aprovar/recusar pedidos

Grupos no Cloud API ficam em `/cloud/groups` (`CLOUD_GROUPS=true`).
[API de Grupos](../guias-api/api-groups.md)

## Labels, Comunidades, Newsletters, Chamadas (instância, WA Web)

- `POST /label/chat`, `/label/message`, `/label/edit`, `GET /label/list` — Labels
- `POST /unlabel/chat`, `/unlabel/message` — Remover labels
- `POST /community/create`, `/community/add`, `/community/remove` — Comunidades
- `POST /newsletter/create`, `GET /newsletter/list`, `POST /newsletter/info`, `/newsletter/link`, `/newsletter/subscribe`, `/newsletter/messages` — Canais
- `POST /call/reject` — Rejeitar chamada

[Labels](../guias-api/api-labels.md) · [Comunidades](../guias-api/api-community.md) ·
[Newsletters](../guias-api/api-newsletter.md) · [Chamadas](../guias-api/api-call.md)

## Typebot (instância)

- `GET|POST /typebot` — Listar/criar bots
- `PUT|DELETE /typebot/:id` — Editar/remover bot
- `GET /typebot/sessions` — Sessões
- `PUT /typebot/sessions/:id/status`, `POST /typebot/changeStatus` — Pausar/retomar sessão
- `DELETE /typebot/sessions/:id` — Remover sessão

## Cloud API (instância, Cloud)

Também respondem sob `/instance/cloud/...` (mesmas rotas, prefixo diferente).

- `GET|PUT /cloud/credentials`, `POST /cloud/verify`, `/cloud/register`, `/cloud/deregister` — Credenciais e registro
- `GET /cloud/diagnostics` — Diagnóstico do token, registro e webhook
- `POST /cloud/read` — Marcar lida e mostrar "digitando"
- `GET|POST /cloud/profile`, `POST /cloud/profile/picture` — Perfil comercial
- `POST /cloud/coexistence/sync` — Pedir contatos e histórico do app WhatsApp Business
- `GET /cloud/marketing-messages/status` — Onboarding da Marketing Messages API
- `GET /cloud/contacts/:contactId`, `POST /cloud/contacts/:contactId/reconcile`, `GET /cloud/identity-events` — Identidades (BSUID)
- `GET /cloud/account-events`, `GET /cloud/account-events/:id` — Eventos da conta
- `GET|POST /cloud/templates`, `GET|PUT|DELETE /cloud/templates/:name/:language`, `POST /cloud/templates/sync` — Templates (alias `/template`)
- `/cloud/business/...` — Números, WABA, analytics, catálogos e produtos
- `POST /cloud/embedded/start`, `GET /cloud/embedded/assets`, `POST /cloud/embedded/select` — Embedded Signup
- `/cloud/flows`, `/cloud/calling`, `/cloud/groups` — Programas opcionais (`CLOUD_FLOWS`, `CLOUD_CALLING`, `CLOUD_GROUPS`)

**Global:**
- `GET|POST /cloud/apps`, `PUT|DELETE /cloud/apps/:appId` — Apps Meta (segredo e verify token)
- `GET /cloud/admin/instances/:instanceId/diagnostics` — Diagnóstico de qualquer instância

**Pública (chamada pela Meta):**
- `GET|POST /webhook/cloud`, `GET|POST /webhook/cloud/:appId` — Webhook (POST assinado)
- `GET /cloud/embedded/callback` — Retorno do Embedded Signup

[Guia do Cloud API](../guias-api/api-cloud.md)

## Outros

- `GET /ws` e `POST /ws/ticket` — Eventos por WebSocket ([Sistema de Eventos](../recursos-avancados/events-system.md))
- `GET /passkey-ceremony/:token` e `POST .../response`, `.../confirm` — Pareamento por passkey ([guia](../guias-api/passkey-pairing.md))
- `GET /manager` — Painel web

---

## Recursos Adicionais

- **Swagger UI**: http://localhost:8081/swagger/index.html
- [Visão Geral da API](../guias-api/api-overview.md)
- [Autenticação](../conceitos-core/authentication.md)
- [Sistema de Eventos](../recursos-avancados/events-system.md)
- [Códigos de Erro](error-codes.md)
