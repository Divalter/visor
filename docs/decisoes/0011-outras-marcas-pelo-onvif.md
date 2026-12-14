# 0011 — Outras marcas pelo ONVIF

**Status:** Decidido (2026-12-14). Amplia a [0007](0007-cliente-linux-para-gravadores.md).

## Contexto

Na rede de uso há gravadores de outras marcas ao lado dos Intelbras (o
primeiro caso é um Hikvision). Quem usa o Visor quer ver todos no mesmo
mosaico. Cada fabricante tem a sua API própria, e para algumas delas só há
documentação sob NDA ou SDK fechado. Já o **ONVIF** é um padrão aberto, com
especificação pública, que a maioria dos gravadores e câmeras implementa.

## Decisão

- **Escopo:** cliente Linux para gravadores de câmeras:
  - **Intelbras pela API HTTP** pública, como na 0005 e na 0007;
  - **as demais marcas pelo ONVIF** (Core, Media e PTZ; depois Profile G
    para gravações).
- O cadastro ganha o **protocolo**: "Intelbras (API HTTP)" ou "Outras
  marcas (ONVIF)". Nos cadastros pelo ONVIF a porta HTTP é a do ONVIF.
- **No cadastro pelo ONVIF** o Visor:
  - pede a hora do aparelho sem login (`GetSystemDateAndTime`), para o
    token do login levar a hora dele;
  - confere a senha com **um pedido com login** (`GetDeviceInformation`);
    se falhar, para;
  - lê os caminhos dos serviços (`GetCapabilities`), os perfis
    (`GetProfiles`) e o endereço de vídeo de cada perfil (`GetStreamUri`);
  - junta os perfis pela fonte de vídeo: cada fonte é uma câmera, o perfil
    maior é o stream principal e o menor, o extra. Se os perfis não dizem
    a resolução, abre os dois streams da primeira câmera (dois logins
    RTSP), vê qual é o maior e aplica a mesma ordem às outras;
  - guarda no cofre só o **caminho** de cada endereço (sem host, porta,
    usuário ou senha embutidos), e usa o endereço e a porta do cadastro.
    O aparelho pode anunciar o IP da rede interna dele.
- **Login:** WS-Security UsernameToken (digest). Se o aparelho recusar no
  HTTP com um desafio Digest, o mesmo pedido é repetido **uma vez** com o
  Digest do HTTP (o ONVIF Core também aceita), nunca com Basic.
- **O que funciona pelo ONVIF agora:** ao vivo (principal e extra), foto
  (`GetSnapshotUri`), PTZ (`ContinuousMove` e `Stop`; o foco não), relógio
  e, se o gravador oferecer os serviços de busca e de reprodução (Profile
  G), **busca e reprodução de gravações**:
  - a gravação de cada câmera é a de mesma fonte de vídeo
    (`FindRecordings`); se não bater, a de mesmo número no fim da fonte;
    se houver uma por câmera, a da mesma posição;
  - os trechos vêm dos eventos de dados na trilha de vídeo (`FindEvents`,
    `RecordingHistory/Track/State`); sem eventos, o começo e o fim da
    trilha no período, marcado como aproximado;
  - o período vai e volta em UTC, com o fuso que o próprio gravador
    informa (`GetSystemDateAndTime`, hora local − UTC);
  - a reprodução usa o endereço de `GetReplayUri`, com `Require:
    onvif-replay` e `Range: clock=…Z-…Z` no RTSP.
- **Ainda não:** baixar o arquivo da gravação (o ONVIF não entrega o
  `.dav`; seria gravar a reprodução) e configuração (fase 4). A tela
  esconde esses botões e o servidor responde 501 com o motivo.
- **Fontes:** só a especificação pública do ONVIF e ensaios nos aparelhos.
  APIs próprias de outras marcas só com documentação pública, sem NDA.
  **Nunca** SDK, programa cliente ou tráfego capturado de programa de
  outra marca: a sala limpa da 0007 vale para todas.
- **Nomes:** como na 0007, o nome de outra marca só para dizer
  compatibilidade.
- O `.dav` continua só dos Intelbras.

## Consequências

- Em muitos gravadores de outras marcas o ONVIF vem **desligado** de
  fábrica e usa **usuários próprios**. O cadastro avisa isso, e a mensagem
  de senha recusada também.
- O cofre ganha campos novos (protocolo, caminhos dos serviços e, por
  câmera, perfis e caminhos RTSP). Cofres antigos continuam valendo: sem
  protocolo = API HTTP.
- Os caminhos RTSP ficam guardados: o ao vivo não fala ONVIF a cada câmera
  aberta. Se o aparelho mudar os perfis, basta salvar o cadastro de novo.
- O `diagnosticar` ainda tenta os caminhos da API HTTP com login: **não**
  usar contra aparelhos de outras marcas, que podem bloquear o usuário
  depois de poucas falhas.
