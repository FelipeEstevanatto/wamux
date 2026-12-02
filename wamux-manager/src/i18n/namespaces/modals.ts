import { registerNamespace, type Namespace } from '../translations';

/** Translation namespace for TestMessageModal inner labels. */
export const modalsNs: Namespace = {
  pt: {
    'modals.numberRequired': 'Número é obrigatório',
    'modals.messageRequired': 'Mensagem é obrigatória',
    // TestMessageModal UI
    'modals.testTokenMissing': 'Token da instância não encontrado',
    'modals.invalidNumber':
      'Número inválido. Use o formato 55DDXXXXXXXXX.',
    'modals.noMessageId': '(sem id)',
    'modals.testSentSuccess': 'Teste enviado com sucesso!',
    'modals.unknownSendError': 'Erro desconhecido ao enviar.',
    'modals.testSendFailed': 'Falha ao enviar teste',
    'modals.testMessagesTitle': 'Testar mensagens - {name}',
    'modals.targetNumber': 'Número de destino (com DDI)',
    'modals.targetNumberHint':
      'Somente dígitos. O DDI brasileiro é 55.',
    'modals.testMode': 'Modo de teste',
    'modals.sentSuccess': 'Enviado com sucesso',
    'modals.messageId': 'messageId:',
    'modals.sendFailed': 'Falha no envio',
    'modals.sending': 'Enviando...',
    'modals.sendTest': 'Enviar teste',

    // TestMessageModal scenarios (group labels)
    'modals.group.button': 'Botões interativos (/send/button)',
    'modals.group.list': 'Lista (/send/list)',
    'modals.group.carousel': 'Carrossel (/send/carousel)',

    // TestMessageModal scenarios (labels + descriptions)
    'modals.scenario.btnReply1.label': 'Reply (1 botão)',
    'modals.scenario.btnReply1.desc':
      'Um botão do tipo reply (quick_reply).',
    'modals.scenario.btnReply3.label': 'Reply (3 botões - limite)',
    'modals.scenario.btnReply3.desc':
      'Três botões reply. Limite máximo permitido pelo servidor.',
    'modals.scenario.btnCopy.label': 'CTA Copy',
    'modals.scenario.btnCopy.desc':
      'Botão que copia um código para a área de transferência.',
    'modals.scenario.btnUrl.label': 'CTA URL',
    'modals.scenario.btnUrl.desc':
      'Botão que abre um link no navegador.',
    'modals.scenario.btnCall.label': 'CTA Call',
    'modals.scenario.btnCall.desc':
      'Botão que inicia uma ligação telefônica.',
    'modals.scenario.btnPix.label': 'PIX (sozinho)',
    'modals.scenario.btnPix.desc':
      'Pagamento Pix. O servidor exige que seja o único botão.',
    'modals.scenario.btnCtaGroup.label': 'CTAs agrupados (copy + url + call)',
    'modals.scenario.btnCtaGroup.desc':
      'Combinação recomendada para aparecer no WhatsApp Web. NÃO mistura com reply.',
    'modals.scenario.list.label': 'Lista com seções',
    'modals.scenario.list.desc':
      'Menu de seleção única com duas seções (Planos e Suporte).',
    'modals.scenario.carouselReply.label': 'Carrossel com botões REPLY',
    'modals.scenario.carouselReply.desc':
      '4 cards (Básico, Pro, Business, Enterprise) com botões do tipo REPLY.',
    'modals.scenario.carouselUrl.label': 'Carrossel com botão URL',
    'modals.scenario.carouselUrl.desc':
      '4 cards (Site, Docs, GitHub, Comunidade). No carrossel o link vai no campo `id`.',
    'modals.scenario.carouselCall.label': 'Carrossel com botão CALL',
    'modals.scenario.carouselCall.desc':
      '3 cards (Atendimento, Suporte, Financeiro). No carrossel o telefone vai no campo `id`.',
    'modals.scenario.carouselCopy.label': 'Carrossel com botão COPY',
    'modals.scenario.carouselCopy.desc':
      '4 cards com cupons distintos usando o campo `copyCode`.',

    // TestMessageModal payload content
    'modals.payload.businessHours': 'Horário comercial',
    'modals.payload.copyCoupon': 'Copiar cupom',
    'modals.payload.openSite': 'Abrir site',
    'modals.payload.callNow': 'Ligar agora',
    'modals.payload.learnMore': 'Saber mais',
    'modals.payload.reply1.title': 'Teste - Reply único',
    'modals.payload.reply1.desc': 'Um botão do tipo reply.',
    'modals.payload.confirm': 'Confirmar',
    'modals.payload.reply3.title': 'Teste - 3 Reply (limite)',
    'modals.payload.reply3.desc': 'Três botões reply.',
    'modals.payload.optionA': 'Opção A',
    'modals.payload.optionB': 'Opção B',
    'modals.payload.optionC': 'Opção C',
    'modals.payload.copy.title': 'Teste - CTA Copy',
    'modals.payload.copy.desc': 'Botão COPY com código a ser copiado.',
    'modals.payload.url.title': 'Teste - CTA URL',
    'modals.payload.url.desc': 'Botão que abre um link.',
    'modals.payload.call.title': 'Teste - CTA Call',
    'modals.payload.call.desc': 'Botão que inicia uma ligação.',
    'modals.payload.pix.title': 'Teste - PIX',
    'modals.payload.pix.desc': 'Botão Pix (envia sozinho).',
    'modals.payload.pix.storeName': 'Minha Loja',
    'modals.payload.ctaGroup.title': 'Teste - CTAs agrupados',
    'modals.payload.ctaGroup.desc':
      'copy + url + call (funciona no WhatsApp Web).',
    'modals.payload.list.title': 'Teste - Lista',
    'modals.payload.list.desc': 'Lista interativa com seções e rows.',
    'modals.payload.list.buttonText': 'Ver opções',
    'modals.payload.list.plans': 'Planos',
    'modals.payload.list.basicPlan': 'Plano Básico',
    'modals.payload.list.basicPrice': 'R$ 29,90/mês',
    'modals.payload.list.proPlan': 'Plano Pro',
    'modals.payload.list.proPrice': 'R$ 59,90/mês',
    'modals.payload.list.support': 'Suporte',
    'modals.payload.list.talkToAgent': 'Falar com atendente',
    'modals.payload.list.helpCenter': 'Central de ajuda',
    'modals.payload.list.articlesFaq': 'Artigos e FAQ',
    'modals.payload.carouselReply.body':
      'Teste - Carrossel com botões REPLY',
    'modals.payload.carouselReply.cardABasic': 'Card A - Plano Básico',
    'modals.payload.carouselReply.priceBasic': 'R$ 29,90 / mês',
    'modals.payload.carouselReply.subscribeBasic': 'Assinar Básico',
    'modals.payload.carouselReply.cardBPro': 'Card B - Plano Pro',
    'modals.payload.carouselReply.pricePro': 'R$ 59,90 / mês',
    'modals.payload.carouselReply.subscribePro': 'Assinar Pro',
    'modals.payload.carouselReply.cardCBusiness': 'Card C - Plano Business',
    'modals.payload.carouselReply.priceBusiness': 'R$ 149,90 / mês',
    'modals.payload.carouselReply.subscribeBusiness': 'Assinar Business',
    'modals.payload.carouselReply.cardDEnterprise':
      'Card D - Plano Enterprise',
    'modals.payload.carouselReply.onRequest': 'Sob consulta',
    'modals.payload.carouselReply.talkToSales': 'Falar com vendas',
    'modals.payload.carouselUrl.body': 'Teste - Carrossel com botão URL',
    'modals.payload.carouselUrl.cardASite': 'Card A - Site oficial',
    'modals.payload.carouselUrl.opensMainSite': 'Abre o site principal',
    'modals.payload.carouselUrl.cardBDocs': 'Card B - Documentação',
    'modals.payload.carouselUrl.opensApiDocs': 'Abre os docs da API',
    'modals.payload.carouselUrl.viewDocs': 'Ver documentação',
    'modals.payload.carouselUrl.cardCGithub': 'Card C - GitHub',
    'modals.payload.carouselUrl.opensRepo': 'Abre o repositório',
    'modals.payload.carouselUrl.openGithub': 'Abrir GitHub',
    'modals.payload.carouselUrl.cardDCommunity': 'Card D - Comunidade',
    'modals.payload.carouselUrl.joinCommunity': 'Participe da comunidade',
    'modals.payload.carouselUrl.enterCommunity': 'Entrar na comunidade',
    'modals.payload.carouselCall.body': 'Teste - Carrossel com botão CALL',
    'modals.payload.carouselCall.cardAGeneral': 'Card A - Atendimento geral',
    'modals.payload.carouselCall.callGeneral': 'Ligar - Atendimento',
    'modals.payload.carouselCall.cardBTechSupport':
      'Card B - Suporte técnico',
    'modals.payload.carouselCall.callSupport': 'Ligar - Suporte',
    'modals.payload.carouselCall.cardCFinance': 'Card C - Financeiro',
    'modals.payload.carouselCall.weekdaysHours': 'Seg a Sex, 9h-18h',
    'modals.payload.carouselCall.callFinance': 'Ligar - Financeiro',
    'modals.payload.carouselCopy.body': 'Teste - Carrossel com botão COPY',
    'modals.payload.carouselCopy.cardAFirstCoupon':
      'Card A - Cupom de primeira compra',
    'modals.payload.carouselCopy.discount10': '10% de desconto',
    'modals.payload.carouselCopy.cardBBlackFriday':
      'Card B - Cupom Black Friday',
    'modals.payload.carouselCopy.discount30': '30% de desconto',
    'modals.payload.carouselCopy.cardCAnnual': 'Card C - Cupom anual',
    'modals.payload.carouselCopy.freeTwoMonths': '2 meses grátis',
    'modals.payload.carouselCopy.cardDVip': 'Card D - Cupom VIP',
    'modals.payload.carouselCopy.exclusiveClients':
      'Exclusivo para clientes',
    'modals.payload.carouselCopy.copyVipCoupon': 'Copiar cupom VIP',
  },
  en: {
    'modals.numberRequired': 'Number is required',
    'modals.messageRequired': 'Message is required',
    // TestMessageModal UI
    'modals.testTokenMissing': 'Instance token not found',
    'modals.invalidNumber':
      'Invalid number. Use the format 55DDXXXXXXXXX.',
    'modals.noMessageId': '(no id)',
    'modals.testSentSuccess': 'Test sent successfully!',
    'modals.unknownSendError': 'Unknown error while sending.',
    'modals.testSendFailed': 'Failed to send test',
    'modals.testMessagesTitle': 'Test messages - {name}',
    'modals.targetNumber': 'Destination number (with country code)',
    'modals.targetNumberHint':
      'Digits only. The Brazilian country code is 55.',
    'modals.testMode': 'Test mode',
    'modals.sentSuccess': 'Sent successfully',
    'modals.messageId': 'messageId:',
    'modals.sendFailed': 'Send failed',
    'modals.sending': 'Sending...',
    'modals.sendTest': 'Send test',

    // TestMessageModal scenarios (group labels)
    'modals.group.button': 'Interactive buttons (/send/button)',
    'modals.group.list': 'List (/send/list)',
    'modals.group.carousel': 'Carousel (/send/carousel)',

    // TestMessageModal scenarios (labels + descriptions)
    'modals.scenario.btnReply1.label': 'Reply (1 button)',
    'modals.scenario.btnReply1.desc': 'A reply button (quick_reply).',
    'modals.scenario.btnReply3.label': 'Reply (3 buttons - limit)',
    'modals.scenario.btnReply3.desc':
      'Three reply buttons. Maximum limit allowed by the server.',
    'modals.scenario.btnCopy.label': 'CTA Copy',
    'modals.scenario.btnCopy.desc':
      'Button that copies a code to the clipboard.',
    'modals.scenario.btnUrl.label': 'CTA URL',
    'modals.scenario.btnUrl.desc': 'Button that opens a link in the browser.',
    'modals.scenario.btnCall.label': 'CTA Call',
    'modals.scenario.btnCall.desc':
      'Button that starts a phone call.',
    'modals.scenario.btnPix.label': 'PIX (alone)',
    'modals.scenario.btnPix.desc':
      'Pix payment. The server requires it to be the only button.',
    'modals.scenario.btnCtaGroup.label': 'Grouped CTAs (copy + url + call)',
    'modals.scenario.btnCtaGroup.desc':
      'Recommended combination to appear on WhatsApp Web. Do NOT mix with reply.',
    'modals.scenario.list.label': 'List with sections',
    'modals.scenario.list.desc':
      'Single-select menu with two sections (Plans and Support).',
    'modals.scenario.carouselReply.label': 'Carousel with REPLY buttons',
    'modals.scenario.carouselReply.desc':
      '4 cards (Basic, Pro, Business, Enterprise) with REPLY buttons.',
    'modals.scenario.carouselUrl.label': 'Carousel with URL button',
    'modals.scenario.carouselUrl.desc':
      '4 cards (Site, Docs, GitHub, Community). In the carousel the link goes in the `id` field.',
    'modals.scenario.carouselCall.label': 'Carousel with CALL button',
    'modals.scenario.carouselCall.desc':
      '3 cards (Support, Help Desk, Finance). In the carousel the phone goes in the `id` field.',
    'modals.scenario.carouselCopy.label': 'Carousel with COPY button',
    'modals.scenario.carouselCopy.desc':
      '4 cards with distinct coupons using the `copyCode` field.',

    // TestMessageModal payload content
    'modals.payload.businessHours': 'Business hours',
    'modals.payload.copyCoupon': 'Copy coupon',
    'modals.payload.openSite': 'Open site',
    'modals.payload.callNow': 'Call now',
    'modals.payload.learnMore': 'Learn more',
    'modals.payload.reply1.title': 'Test - Single Reply',
    'modals.payload.reply1.desc': 'A reply button.',
    'modals.payload.confirm': 'Confirm',
    'modals.payload.reply3.title': 'Test - 3 Replies (limit)',
    'modals.payload.reply3.desc': 'Three reply buttons.',
    'modals.payload.optionA': 'Option A',
    'modals.payload.optionB': 'Option B',
    'modals.payload.optionC': 'Option C',
    'modals.payload.copy.title': 'Test - CTA Copy',
    'modals.payload.copy.desc': 'COPY button with a code to be copied.',
    'modals.payload.url.title': 'Test - CTA URL',
    'modals.payload.url.desc': 'Button that opens a link.',
    'modals.payload.call.title': 'Test - CTA Call',
    'modals.payload.call.desc': 'Button that starts a call.',
    'modals.payload.pix.title': 'Test - PIX',
    'modals.payload.pix.desc': 'Pix button (sends on its own).',
    'modals.payload.pix.storeName': 'My Store',
    'modals.payload.ctaGroup.title': 'Test - Grouped CTAs',
    'modals.payload.ctaGroup.desc':
      'copy + url + call (works on WhatsApp Web).',
    'modals.payload.list.title': 'Test - List',
    'modals.payload.list.desc': 'Interactive list with sections and rows.',
    'modals.payload.list.buttonText': 'View options',
    'modals.payload.list.plans': 'Plans',
    'modals.payload.list.basicPlan': 'Basic Plan',
    'modals.payload.list.basicPrice': 'R$ 29.90/month',
    'modals.payload.list.proPlan': 'Pro Plan',
    'modals.payload.list.proPrice': 'R$ 59.90/month',
    'modals.payload.list.support': 'Support',
    'modals.payload.list.talkToAgent': 'Talk to an agent',
    'modals.payload.list.helpCenter': 'Help center',
    'modals.payload.list.articlesFaq': 'Articles and FAQ',
    'modals.payload.carouselReply.body':
      'Test - Carousel with REPLY buttons',
    'modals.payload.carouselReply.cardABasic': 'Card A - Basic Plan',
    'modals.payload.carouselReply.priceBasic': 'R$ 29.90 / month',
    'modals.payload.carouselReply.subscribeBasic': 'Subscribe Basic',
    'modals.payload.carouselReply.cardBPro': 'Card B - Pro Plan',
    'modals.payload.carouselReply.pricePro': 'R$ 59.90 / month',
    'modals.payload.carouselReply.subscribePro': 'Subscribe Pro',
    'modals.payload.carouselReply.cardCBusiness': 'Card C - Business Plan',
    'modals.payload.carouselReply.priceBusiness': 'R$ 149.90 / month',
    'modals.payload.carouselReply.subscribeBusiness': 'Subscribe Business',
    'modals.payload.carouselReply.cardDEnterprise':
      'Card D - Enterprise Plan',
    'modals.payload.carouselReply.onRequest': 'On request',
    'modals.payload.carouselReply.talkToSales': 'Talk to sales',
    'modals.payload.carouselUrl.body': 'Test - Carousel with URL button',
    'modals.payload.carouselUrl.cardASite': 'Card A - Official site',
    'modals.payload.carouselUrl.opensMainSite': 'Opens the main site',
    'modals.payload.carouselUrl.cardBDocs': 'Card B - Documentation',
    'modals.payload.carouselUrl.opensApiDocs': 'Opens the API docs',
    'modals.payload.carouselUrl.viewDocs': 'View documentation',
    'modals.payload.carouselUrl.cardCGithub': 'Card C - GitHub',
    'modals.payload.carouselUrl.opensRepo': 'Opens the repository',
    'modals.payload.carouselUrl.openGithub': 'Open GitHub',
    'modals.payload.carouselUrl.cardDCommunity': 'Card D - Community',
    'modals.payload.carouselUrl.joinCommunity': 'Join the community',
    'modals.payload.carouselUrl.enterCommunity': 'Join the community',
    'modals.payload.carouselCall.body': 'Test - Carousel with CALL button',
    'modals.payload.carouselCall.cardAGeneral': 'Card A - General support',
    'modals.payload.carouselCall.callGeneral': 'Call - General support',
    'modals.payload.carouselCall.cardBTechSupport':
      'Card B - Technical support',
    'modals.payload.carouselCall.callSupport': 'Call - Support',
    'modals.payload.carouselCall.cardCFinance': 'Card C - Finance',
    'modals.payload.carouselCall.weekdaysHours': 'Mon to Fri, 9am-6pm',
    'modals.payload.carouselCall.callFinance': 'Call - Finance',
    'modals.payload.carouselCopy.body': 'Test - Carousel with COPY button',
    'modals.payload.carouselCopy.cardAFirstCoupon':
      'Card A - First purchase coupon',
    'modals.payload.carouselCopy.discount10': '10% off',
    'modals.payload.carouselCopy.cardBBlackFriday':
      'Card B - Black Friday coupon',
    'modals.payload.carouselCopy.discount30': '30% off',
    'modals.payload.carouselCopy.cardCAnnual': 'Card C - Annual coupon',
    'modals.payload.carouselCopy.freeTwoMonths': '2 months free',
    'modals.payload.carouselCopy.cardDVip': 'Card D - VIP coupon',
    'modals.payload.carouselCopy.exclusiveClients': 'Exclusive to customers',
    'modals.payload.carouselCopy.copyVipCoupon': 'Copy VIP coupon',
  },
};

registerNamespace(modalsNs);
