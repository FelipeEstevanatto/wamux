# API de Chamadas

Documentação do endpoint para gerenciar chamadas WhatsApp.

## 📋 Índice

- [Rejeitar Chamada](#rejeitar-chamada)

---

## Rejeitar Chamada

Rejeita uma chamada recebida no WhatsApp.

**Endpoint**: `POST /call/reject`

**Headers**:
```
Content-Type: application/json
apikey: SUA-CHAVE-API
```

**Body**:
```json
{
  "callCreator": "5511999999999@s.whatsapp.net",
  "callId": "ABC123XYZ"
}
```

**Parâmetros**:

| Campo | Tipo | Obrigatório | Descrição |
|-------|------|-------------|-----------|
| `callCreator` | string (JID) | ✅ Sim | JID de quem está ligando |
| `callId` | string | ✅ Sim | ID da chamada |

**Nota**: Os dados da chamada (`callCreator` e `callId`) são recebidos via webhook quando uma chamada chega. Você deve capturar esses dados do evento `call` para usar este endpoint.

**Resposta de Sucesso (200)**:
```json
{
  "message": "success"
}
```

**Resposta de Erro (400)**:
```json
{
  "error": "invalid request body"
}
```

**Resposta de Erro (500)**:
```json
{
  "error": "instance not found"
}
```

**Exemplo cURL**:
```bash
curl -X POST http://localhost:8081/call/reject \
  -H "Content-Type: application/json" \
  -H "apikey: SUA-CHAVE-API" \
  -d '{
    "callCreator": "5511999999999@s.whatsapp.net",
    "callId": "ABC123XYZ"
  }'
```

---

## Fluxo Completo de Rejeição Automática

### 1. Receber Evento de Chamada via Webhook

Quando alguém liga para sua instância, você recebe um webhook:

```json
{
  "event": "CallOffer",
  "instanceId": "8f2c1b9e-1c4d-4f7a-9a51-2b6f0e7d3c11",
  "instanceName": "minha-instancia",
  "data": {
    "From": "5511999999999@s.whatsapp.net",
    "Timestamp": "2026-11-15T14:30:00Z",
    "CallCreator": "5511999999999@s.whatsapp.net",
    "CallCreatorAlt": "",
    "CallID": "ABC123XYZ",
    "GroupJID": "",
    "RemotePlatform": "android",
    "RemoteVersion": "2.26.1.1"
  }
}
```

### 2. Rejeitar Automaticamente

No seu servidor que recebe webhooks, quando chegar um evento de chamada:
1. Capture `data.CallID` e `data.CallCreator` do evento `CallOffer`
2. Faça uma requisição POST para `/call/reject`
3. Use os dados capturados como `callId` e `callCreator`

Dessa forma, chamadas são rejeitadas automaticamente assim que chegam.

### 3. Rejeição Seletiva

Para rejeitar apenas chamadas de números não autorizados:
1. Mantenha uma lista de números permitidos
2. Ao receber evento de chamada, verifique se o número está na lista
3. Se não estiver, rejeite a chamada usando o endpoint `/call/reject`
4. Se estiver autorizado, não faça nada (deixe tocar)

---

## Casos de Uso

### 1. Rejeitar Todas as Chamadas

Útil para contas de atendimento que só respondem via mensagens:
1. Configure seu webhook para receber eventos de chamada
2. Quando receber o evento `CallOffer`, rejeite imediatamente
3. Envie uma mensagem de texto explicando que não atende chamadas

### 2. Horário Comercial

Rejeitar chamadas fora do horário de trabalho:
1. Ao receber evento de chamada, verifique o horário atual
2. Se estiver fora do horário comercial (ex: Segunda a Sexta, 9h-18h), rejeite
3. Envie mensagem informando o horário de atendimento

### 3. Rejeitar Chamadas de Vídeo

Aceitar apenas chamadas de áudio:
1. O evento não tem um campo `isVideo`: o tipo vem no nó bruto da oferta,
   `data.Data`, que traz um filho `video` em chamadas de vídeo
2. Se houver o filho `video`, rejeite a chamada
3. Envie mensagem pedindo para ligar com chamada de voz

---

## Limitações e Observações

### Limitações do WhatsApp

1. **Não é possível aceitar chamadas via API**: A API do WhatsApp Multi-Device não permite aceitar chamadas programaticamente. Você só pode rejeitá-las.

2. **Chamadas em grupos**: Chamadas em grupos também disparam o evento, mas o campo `isGroup` será `true`.

3. **Timing**: A rejeição deve ser feita rapidamente. Se demorar muito, a chamada pode cair antes da rejeição.

### Boas Práticas

1. **Sempre responda ao webhook rapidamente**: Rejeite a chamada em menos de 2 segundos para evitar timeout.

2. **Envie mensagem explicativa**: Após rejeitar, informe o usuário o motivo via mensagem de texto.

3. **Log de chamadas rejeitadas**: Mantenha registro para análise, salvando data/hora, número, ID da chamada e motivo da rejeição.

4. **Tratamento de erros**: Sempre trate possíveis erros na rejeição para evitar que seu webhook trave ao falhar em rejeitar uma chamada.

---

## Códigos de Erro Comuns

| Código | Erro | Solução |
|--------|------|---------|
| 400 | `invalid request body` | Verifique formato do JSON |
| 500 | `instance not found` | Instância não conectada |
| 500 | `error reject call` | Chamada não existe ou já expirou |

---

## Estrutura do Evento de Chamada

Quando você recebe um webhook de chamada, a estrutura é:

```json
{
  "event": "CallOffer",
  "instanceId": "8f2c1b9e-1c4d-4f7a-9a51-2b6f0e7d3c11",
  "instanceName": "minha-instancia",
  "data": {
    "From": "5511999999999@s.whatsapp.net",
    "Timestamp": "2026-11-15T14:30:00Z",
    "CallCreator": "5511999999999@s.whatsapp.net",
    "CallCreatorAlt": "",
    "CallID": "ABC123XYZ",
    "GroupJID": "",
    "RemotePlatform": "android",
    "RemoteVersion": "2.26.1.1"
  }
}
```

O evento é `CallOffer` (categoria `CALL` no `subscribe`). Depois vêm
`CallAccept`, `CallTerminate`, `CallOfferNotice` e `CallRelayLatency`, com os
mesmos campos básicos.

**Campos**:
- `CallID`: ID único da chamada (use como `callId` em `/call/reject`)
- `CallCreator`: JID de quem está ligando (use como `callCreator`)
- `From`: JID de onde a chamada veio
- `Timestamp`: Quando a chamada foi iniciada
- `GroupJID`: Preenchido quando é uma chamada em grupo
- `RemotePlatform`, `RemoteVersion`: aparelho de quem liga

---

## Configuração de Webhooks

Para receber eventos de chamada, configure o webhook:

```env
WEBHOOK_URL=https://seu-servidor.com/webhook
```

Certifique-se de que seu servidor:
1. Aceita requisições POST
2. Responde rapidamente (< 5 segundos)
3. Retorna status 200 para confirmar recebimento

---

## Próximos Passos

- [Sistema de Eventos](../recursos-avancados/events-system.md) - Configurar webhooks
- [API de Mensagens](./api-messages.md) - Enviar mensagem após rejeitar
- [API de Usuários](./api-user.md) - Gerenciar contatos
- [Visão Geral da API](./api-overview.md)

---

**Documentação gerada para WaMux v1.0**
