# 0005 — Falar com o gravador só por RTSP e pela API HTTP pública

**Status:** Decidido (2026-12-14)

## Contexto

Para ver e controlar os gravadores no Linux (ao vivo, busca, download,
PTZ), o davlivre precisa falar com o aparelho. Há três caminhos:
- **o SDK do fabricante:** é fechado e não pode ser redistribuído;
- **imitar o programa do fabricante:** exigiria desmontá-lo, o que os termos
  dele proíbem;
- **o que o próprio aparelho oferece por padrão aberto:** RTSP para o vídeo
  e a API HTTP (CGI) que o fabricante documenta publicamente.

## Decisão

- **Vídeo (ao vivo e reprodução):** RTSP (RFC 2326) por TCP intercalado,
  RTP (RFC 3550) com H.264 (RFC 6184) ou H.265 (RFC 7798). Só a faixa de
  vídeo, por enquanto.
- **Controle e consulta:** só endpoints da API HTTP **documentada
  publicamente**, em `internal/aparelho`. Hoje são:
  - identificação: `magicBox.cgi` (`getDeviceType`, `getSystemInfo`);
  - nomes dos canais: `configManager.cgi` (`ChannelTitle`);
  - relógio: `global.cgi` (`getCurrentTime`);
  - foto: `snapshot.cgi`;
  - busca de gravações: `mediaFileFind.cgi`;
  - download de gravação: `RPC_Loadfile`;
  - PTZ: `ptz.cgi`.
- **Busca na rede:** WS-Discovery (OASIS, o mesmo que o ONVIF usa para
  achar aparelhos). Um `Probe` em multicast `239.255.255.250:3702` com
  TTL 1, que não passa do roteador, só quando o usuário clica em "Buscar
  na rede". O davlivre escuta as respostas por 3 s e mostra IP, nome e
  modelo; o cadastro continua pedindo usuário e senha. Aparelho com ONVIF
  desligado não aparece e é cadastrado pelo endereço.
- **Endpoint novo:** só entra com a fonte pública registrada (documento e
  seção) em `docs/api-aparelho.md`. Comportamento que só o aparelho mostra
  é confirmado num gravador de teste e anotado lá também.
- **Autenticação (`internal/digest`):**
  - Digest (RFC 7616/2617) no HTTP e no RTSP;
  - uma só tentativa assinada por pedido: um 401 depois de assinar é senha
    recusada, sem repetir (há aparelho que bloqueia o usuário);
  - Basic só quando é o único método oferecido; o programa marca o
    gravador (`SoBasic`) para avisar o usuário;
  - redirecionamento nunca é seguido.
- **Ensaio:** `internal/falso` é um gravador fictício (HTTP com Digest e
  RTSP) para os testes. Gravador real só o de teste, fora do repo.

## Consequências

- Recurso que só existe pelo SDK ou pela nuvem/P2P fica de fora.
- Firmware que não segue a documentação pública vira um caso registrado em
  `docs/api-aparelho.md`, não uma adivinhação no código.
