# Como o Visor fala com o gravador

Fatos da API HTTP e do RTSP dos gravadores, cada um com a fonte
(ver [ADR 0005](decisoes/0005-api-publica-dos-aparelhos.md)). Só entra
aqui o que vem de documentação pública, de padrão aberto ou de ensaio no
nosso gravador de teste. Nunca do programa ou do SDK do fabricante.

## Fontes

- **[A] "API of HTTP Protocol Specification", V3.26, 2023-02-28**: publicada
  abertamente por um fabricante de câmeras compatíveis com a mesma API, em
  `https://cdn.shopify.com/s/files/1/0747/5383/5293/files/HTTP_API_3.26.pdf`
  (consultada em 2026-12-14). O documento não traz aviso de
  confidencialidade nem de NDA. Não é versionado aqui.
- **Não usar:** cópias de documentos marcados como NDA ou confidenciais
  (há várias em sites de compartilhamento), nem o programa ou o SDK do
  fabricante.
- **Documentação da própria Intelbras:** ela entrega a API e o SDK só por
  pedido ao suporte, sem suporte ao uso. Se for pedida, ler os termos antes:
  se vier com NDA ou restrição, não entra aqui.

## Endpoints em uso

| Para quê | Endpoint | Fonte |
|---|---|---|
| Tipo do aparelho | `magicBox.cgi?action=getDeviceType` | [A] 4.6.8 Get Device Type |
| Série e versão | `magicBox.cgi?action=getSystemInfo` | [A] 4.6.12 Get System Information |
| Fabricante | `magicBox.cgi?action=getVendor` | [A] 4.6.14 Get Vendor Information |
| Firmware (versão + build) | `magicBox.cgi?action=getSoftwareVersion` | [A] 4.6.15 Get Software Information |
| Versão de hardware | `magicBox.cgi?action=getHardwareVersion` | [A] 4.6.9 Get Hardware Version |
| Número de série | `magicBox.cgi?action=getSerialNo` | [A] 4.6.10 Get Serial Number of Device |
| Câmeras IP de um NVR | `LogicDeviceManager.cgi?action=getCameraAll` | [A] 4.6.25 Acquiring All Available Resources |
| Nomes dos canais | `configManager.cgi?action=getConfig&name=ChannelTitle` | [A] 4.5.6 [Config] Channel Title |
| Nº de entradas locais (reserva) | `devVideoInput.cgi?action=getCollect` | [A] 4.5.7 Get Video Input Channels Device Supported |
| Nº de entradas IP (reserva) | `magicBox.cgi?action=getProductDefinition&name=MaxRemoteInputChannels` | [A] 4.5.9 Get Max Remote Input Channels |
| Relógio | `global.cgi?action=getCurrentTime` | [A] 4.6.2 Get Current Time |
| Foto | `snapshot.cgi?channel=N` | [A] 4.4.2 Get a Snapshot |
| Busca de gravações | `mediaFileFind.cgi` (`factory.create`, `findFile`, `findNextFile`, `close`, `destroy`) | [A] 4.10.5 Find Media Files |
| Alertas gravados (por evento) | o mesmo `mediaFileFind.cgi` com `condition.Flags[0]=Event`; o evento de cada item vem em `items[i].Events[0]` (ex.: `VideoMotion`, `VideoBlind`, `VideoLoss`) | [A] 4.10.5 Find Media Files (campos `Flags`/`Events` da condição) |
| Download | `RPC_Loadfile/<caminho>` | [A] 4.10.13 Download Media File with the File Name |
| PTZ | `ptz.cgi?action=start\|stop&channel=N&code=...&arg1&arg2&arg3` | [A] 8.1.5 PTZ Control |
| Ler/gravar configuração | `configManager.cgi?action=getConfig&name=G` / `action=setConfig&G.chave=valor&...` | [A] seções `[Config]` de cada grupo, abaixo |
| ↳ NTP | `NTP` | [A] 4.8.11 [Config] NTP |
| ↳ Fuso e horário de verão | `Locales` | [A] 4.6.4 [Config] Locales |
| ↳ Rede | `Network` | [A] 4.8.3 [Config] Network Basic Config |
| ↳ RTSP | `RTSP` | [A] 4.8.12 [Config] RTSP |
| ↳ Login no ONVIF | `UserGlobal.OnvifLoginCheck` | [A] 4.8.14 [Config] Onvif Service Authorization |
| ↳ SSH | `SSHD` | [A] 4.8.15 [Config] SSHD Config |
| ↳ UPnP / DDNS | `UPnP`, `DDNS` | [A] 4.8.9 [Config] UPnP, 4.8.5 [Config] DDNS |
| ↳ Codificação | `Encode` | [A] 4.5.4 [Config] Encode of Media |
| ↳ Sobreposição (OSD) | `VideoWidget` | [A] 4.5.11 [Config] Video Widget |
| ↳ Detecção de movimento | `MotionDetect` | [A] 4.5.25 [Config] Motion Detect |
| ↳ Perda de vídeo | `LossDetect` | [A] [Config] Video Loss Detect |
| ↳ Câmera obstruída | `BlindDetect` | [A] [Config] Video Blind Detect |
| ↳ Imagem (cor) | `VideoColor` | [A] [Config] Video Color |
| ↳ Geral | `General` | [A] 4.6.1 [Config] General |
| Opções de codificação | `encode.cgi?action=getConfigCaps&channel=N` | [A] 4.5.3 Get Encode Config Capability |
| Interfaces de rede | `netApp.cgi?action=getInterfaces` | [A] 4.8.1 Get Network Interfaces |
| Acertar o relógio | `global.cgi?action=setCurrentTime&time=AAAA-MM-DD%20hh:mm:ss` | [A] 4.6.3 Set Current Time |
| Reiniciar | `magicBox.cgi?action=reboot` | [A] 4.6.20 Reboot |

**Detalhes que o código segue:**
- **Numeração dos canais:** o `ChannelTitle` começa em 0 (o Visor soma
  1); `snapshot.cgi`, `findFile` (`condition.Channel`) e `ptz.cgi` começam
  em 1 ([A] 4.5.6, 4.4.2, 4.10.5, 8.1.5).
- **Título da câmera:** `|` é quebra de linha (até duas linhas); o
  Visor mostra como espaço ([A] 4.5.6).
- **Erro com HTTP 200:** o corpo vem como `Error` na primeira linha e o
  detalhe na segunda ([A] "Response" no início do documento).
- **"Invalid Authority" (HTTP 200):** no MHDX 1016 é a resposta para
  **senha errada** (ensaio de 2026-12-14); também pode ser usuário sem
  permissão. Como não dá para separar, o cadastro para no primeiro
  "Invalid Authority" (nada de pedidos a mais, que seriam mais logins
  errados). Só com o login já provado, se os nomes das câmeras forem
  negados, o Visor conta as entradas (locais + IP) e usa nomes genéricos.
- **Tecnologias da câmera (ícones na tela):** derivadas do que a
  identificação já lê, sem endpoint novo. **Codec** e **resolução** do
  stream principal vêm do grupo `Encode`
  (`Encode[n].MainFormat[0].Video.Compression`/`.Video.resolution`);
  **áudio** do mesmo grupo (`.MainFormat[0].AudioEnable` ou
  `.MainFormat[0].Audio.Compression` preenchido); **movimento** do grupo
  `MotionDetect` (`MotionDetect[n].Enable`, leitura à parte, best-effort);
  **PoE** de `getCameraAll` (`camera[n].DeviceInfo.PoE`); **PTZ** só quando
  o gravador fala ONVIF (`GetProfiles` com nó PTZ). Detectar PTZ e
  infravermelho nos gravadores por CGI ainda não tem fonte pública
  confiável — fica para ensaio (ADR 0021).
- **Configuração:** a resposta de `getConfig` vem como `table.G.chave=valor`
  (o Visor tira o `table.`); a de `setConfig` é `OK` ou `Error` + detalhe.
  Em `setConfig` a chave vai como está (`Encode[0].MainFormat[0].Video.BitRate`)
  e o valor escapado, com espaço como `%20`. Os índices de `Encode[n]` e
  `ChannelTitle[n]` começam em 0. Booleanos podem vir como `true`/`false` ou
  `1`/`0`; o Visor grava no mesmo formato que leu.
- **Fuso:** `NTP.TimeZone` é um índice da tabela do aparelho; **22 =
  Brasília** (conferido em campo). Ligar o NTP com
  `Locales.DSTEnable=true` adianta uma hora: desligar antes.
- **Varredura (ADR 0009):** sem credencial, `getDeviceType` responde 401
  com `WWW-Authenticate: Digest realm="..."`; o realm costuma trazer o
  modelo ou a série (ex.: `Login to <série>`, visto num gravador de teste).
  Só isso é lido. Na 37777 só se testa se a porta abre.
- **Hora na busca:** `AAAA-MM-DD hh:mm:ss`, com o espaço como `%20`
  ([A] 4.10.5, exemplo).

## Sobreposição (OSD): o grupo `VideoWidget`

Fonte: [A] 4.5.11 [Config] Video Widget. Lido/gravado como qualquer grupo
(`configManager.cgi` getConfig/setConfig). Chaves por canal
`VideoWidget[ch].…`, com **`ch` começando em 0** (= câmera 1, igual ao
`ChannelTitle`). Elementos que o Visor usa:

- **Nome da câmera:** `VideoWidget[ch].ChannelTitle`
  - `.EncodeBlend` (bool) — liga/desliga a sobreposição (`false` = não
    aparece).
  - `.Rect[0..3]` (int, **0–8191**) — posição. No título só valem
    `Rect[0]` (left) e `Rect[1]` (top); o doc manda `Rect[2]=Rect[0]` e
    `Rect[3]=Rect[1]`.
  - `.FrontColor[0..3]` / `.BackColor[0..3]` (int 0–255, RGBA).
  - O **texto** do nome não é daqui: fica em `ChannelTitle[n].Name`.
- **Data/hora:** `VideoWidget[ch].TimeTitle`
  - `.EncodeBlend` (bool), `.Rect[0..3]` (0–8191), cores como acima.
  - `.ShowWeek` (bool) — mostra o dia da semana junto.
- **Marca d'água (texto livre):** `VideoWidget[ch].UserDefinedTitle[0]`
  (só o índice 0 vale; os outros são reservados)
  - `.Text` (string) — o texto; `|` quebra linha (até 2 linhas).
  - `.EncodeBlend` (bool), `.TextAlign` (int), `.Rect[0..3]` (0–8191),
    cores como acima.
  - O aparelho só sobrepõe **texto**, não imagem/logo.
- **`Rect`** é `[left, top, right, bottom]` no espaço **0–8191**. O Visor
  mapeia os quatro cantos para valores prontos (margem pequena nas bordas).
- `VideoWidget[ch].Covers[CoReg]` (máscaras de privacidade) existe no mesmo
  grupo, mas é outro assunto (ver 4.5.18 PrivacyMasking); o Visor não mexe.

## Configuração da câmera (movimento, imagem, alertas)

A tela "Configurar" de cada câmera (botão no modo tela cheia) lê e grava
quatro grupos pelo mesmo `configManager.cgi`. Chaves por canal, com **`ch`
começando em 0** (= câmera 1). Num NVR o gravador repassa o ajuste à câmera IP.

- **Detecção de movimento — `MotionDetect[ch]`** ([A] 4.5.25):
  - `MotionDetect[ch].Enable` (bool) liga/desliga.
  - **Sensibilidade e área:** `MotionDetect[ch].MotionDetectWindow[0]`:
    `.Sensitive` (0–100, padrão 60), `.Threshold` (padrão 5) e
    `.Region[r]` para `r` = 0..17 (18 linhas). Cada `Region[r]` é um inteiro
    **bitmask de 22 colunas** (bit `c` = coluna `c` vigiada); linha toda
    ligada = `4194303` (2²²−1). A grade na tela é 22×18.
  - **Ações:** `MotionDetect[ch].EventHandler.*` — `RecordEnable`,
    `SnapshotEnable`, `MailEnable`, `BeepEnable` (e outras que o Visor não
    mexe: `AlarmOutEnable`, `PtzLinkEnable`, `Delay`, `Dejitter`…).
  - **Agenda:** `EventHandler.TimeSection[dia][periodo]`, `dia` 0..6 e
    `periodo` 0..5, valor `"W HH:MM:SS-HH:MM:SS"` (W = 1 ativo / 0 inativo).
    O Visor edita um período (`[dia][0]`) por dia e não mexe nos demais.
- **Imagem — `VideoColor[ch][perfil]`:** `.Brightness`, `.Contrast`,
  `.Saturation`, `.Hue`, `.Gamma` (0–100); `perfil` 0 = dia, 1 = noite (há
  `.Name` e `.TimeSection`). O Visor ajusta o perfil de dia (`[ch][0]`).
  Note o **índice duplo** `VideoColor[ch][perfil]` (a chave aceita índices
  seguidos: `VideoColor[0][0].Brightness`).
- **Perda de vídeo — `LossDetect[ch]`** e **câmera obstruída —
  `BlindDetect[ch]`:** `.Enable` (bool) + `.EventHandler.*` com as mesmas
  ações/agenda do movimento. O Visor liga/desliga e mexe nas ações.

Nenhum desses grupos é "arriscado" (não corta o acesso ao gravador), então
gravam sem a confirmação extra. Nada aqui lê ou grava senha.

## Informações do aparelho (no cadastro)

O cadastro mostra, na aba "Informações", o endereço (IP e porta) e o
protocolo que estão no próprio cadastro, mais a identificação lida ao vivo do
aparelho. Os dados lidos são guardados no cofre (campo `detalhes`) e relidos a
cada abertura; se o aparelho estiver fora do ar, mostram-se os guardados.

- **Pela API HTTP (Intelbras):** fabricante (`getVendor`), modelo
  (`getDeviceType`), versão de hardware (`getHardwareVersion`), firmware
  (`getSoftwareVersion`, no formato `versão,build:AAAA-MM-DD`, que o Visor
  separa), número de série (`getSerialNo`, com `getSystemInfo.serialNumber`
  de reserva) e **MAC** (do grupo `Network`, chave
  `table.Network.<interface>.PhysicalAddress` da interface padrão — [A] 4.8.3;
  só o MAC é extraído, o resto da configuração de rede é descartado). O
  **estado de codificação** de cada câmera (resolução, codec e FPS do stream
  principal) vem do grupo `Encode` ([A] 4.5.4, chaves
  `Encode[ch].MainFormat[0].Video.resolution|Compression|FPS`).
  É best-effort: o primeiro pedido prova o login (se falhar, para), e os
  demais, se falharem, são só pulados.
- **Pelo ONVIF:** só o que `GetDeviceInformation` dá — fabricante, modelo,
  firmware, série e `HardwareId`. Sem MAC e sem estado por canal.
- **Câmeras IP de um NVR:** `getCameraAll` ([A] 4.6.25) lista cada câmera
  ligada ao NVR com IP (`DeviceInfo.Address`), modelo (`DeviceType`), série,
  MAC, nome (`VideoInputs[0].Name`), protocolo e se é PoE. A resposta pode
  trazer a **senha** da câmera em texto puro (`DeviceInfo.Password`); o Visor
  **ignora** esse campo (só lê os não sensíveis). Nos ensaios, as câmeras PoE
  vieram **sem** senha (o NVR guarda o segredo delas) e num IP interno
  (`10.1.1.x`), alcançável só através do gravador.
- **Estado online das câmeras:** `getCameraState` ([A] 4.6.29, caminho REST
  `/cgi-bin/api/LogicDeviceManager/getCameraState`) daria o `connectionState`
  de cada canal, mas é de uma versão de API mais nova: no firmware ensaiado
  (NVD 3116 P, V4.000.00IB001.2) **todas as formas respondem 400 "Bad
  Request!"** (CGI e REST). Por isso o Visor **não** mostra o estado online;
  `getCameraAll` só diz se a câmera está **habilitada** na configuração, que
  não é o mesmo que "conectada".

## Autenticação

- Digest (RFC 7616/2617) no HTTP e no RTSP; Basic só em firmware que não
  oferece outra coisa. Fonte: as RFCs e ensaio.

## Modo seguro (API só por HTTPS)

Firmware novo pode desligar a API por HTTP puro e servi-la só por **HTTPS**
(TLS, porta 443). Nesse modo:

- os CGI em `http://aparelho/cgi-bin/...` (porta 80) respondem **404**,
  antes mesmo de pedir senha;
- `https://aparelho/cgi-bin/...` (porta 443) responde **401** com o desafio
  Digest normal (`realm="Login to <nº de série>"`) e funciona igual;
- o ONVIF por HTTP puro responde **403** pedindo HTTPS.

O certificado é próprio do aparelho (autoassinado): o Visor fala TLS sem
conferir a cadeia (aparelho da rede local, sem CA). O cadastro **detecta
sozinho**: se a API HTTP der 404, tenta de novo por HTTPS na 443 e, se
responder, grava o gravador como `Seguro` (campo `seguro` no cofre; a
`PortaHTTP` passa a ser a do TLS). Há também a caixa "Usar HTTPS" no
formulário e a opção `visor diagnosticar --https`. Fonte: diagnóstico de
campo (ver ensaios).

**Vídeo no modo seguro: RTSP dentro do TLS, na porta HTTPS (443).** A mesma
porta da API atende RTSP: um `OPTIONS … RTSP/1.0` logo depois do TLS recebe
`RTSP/1.0 401` com o desafio Digest normal. A 554 aceita a conexão, mas fica
muda (nem RTSP puro, nem TLS), embora o `GetStreamUri` ainda a indique (com
`tls=true`); a 322 da RFC 7826 está fechada. Fonte: ensaio de 2026-12-16.

- Gravador `Seguro` pede o ao vivo e a reprodução na `PortaHTTP`, por TLS; a
  porta RTSP do cadastro não é usada.
- A mesma porta aceita também o túnel RTSP sobre HTTP (GET/POST com
  `x-sessioncookie`, do ONVIF Streaming); o Visor não precisa dele.
- Se o TLS falhar, o Visor **não** volta sozinho para o RTSP puro: mostra o
  erro com a porta.
- Confirmado com login no NVD 3116 P: `/cam/realmonitor` aceita o PLAY, H.265
  (2026-12-16). A reprodução (`/cam/playback`) ainda não foi ensaiada nele.

## Vídeo

- RTSP (RFC 2326), RTP (RFC 3550), H.264 (RFC 6184), H.265 (RFC 7798).

| Para quê | Caminho RTSP | Fonte |
|---|---|---|
| Ao vivo | `/cam/realmonitor?channel=N&subtype=0\|1` (0 = principal, 1 = extra) | [A] 4.1.1 Get Real-Time Stream |
| Reprodução | `/cam/playback?channel=N&starttime=AAAA_MM_DD_hh_mm_ss&endtime=...` | [A] 4.1.2 Get Playback Stream |

A reprodução **não** leva `subtype` ([A] 4.1.2 não tem esse parâmetro).

## ONVIF (padrão aberto)

- **Fonte:** especificações públicas ONVIF Core, Media e PTZ
  (onvif.org), e o OASIS WSS UsernameToken Profile 1.0 para o login:
  `Digest = Base64(SHA1(nonce + created + senha))`. Usado no cadastro
  "Outras marcas (ONVIF)" ([ADR 0011](decisoes/0011-outras-marcas-pelo-onvif.md))
  e no `visor diagnosticar`.
- **Serviço do dispositivo:** sempre em `/onvif/device_service` (Core).
- **Em uso:**

| Para quê | Pedido | Serviço |
|---|---|---|
| Hora do aparelho, sem login (o token leva a hora dele) | `GetSystemDateAndTime` | dispositivo |
| Conferir a senha, fabricante e modelo | `GetDeviceInformation` | dispositivo |
| Caminhos dos serviços de mídia e PTZ (`XAddr`; só o caminho é usado) | `GetCapabilities` (`All`) | dispositivo |
| Lista dos serviços por namespace; único que mostra o Media2 (`ver20/media`) | `GetServices` | dispositivo |
| Câmeras pelo Media2, se a mídia antiga vier vazia (`Type=All`) | `GetProfiles` | Media2 |
| Câmeras: perfis, fonte de vídeo (`SourceToken`), resolução, PTZ | `GetProfiles` | mídia |
| Endereço RTSP de cada perfil | `GetStreamUri` (RTP-Unicast, RTSP) | mídia |
| Foto (JPEG por HTTP, com Digest se pedir) | `GetSnapshotUri` | mídia |
| PTZ: mover e parar (velocidade de −1 a 1) | `ContinuousMove`, `Stop` | PTZ |
| Gravações: token, fonte de vídeo (`SourceId`), trilhas e período | `FindRecordings`, `GetRecordingSearchResults`, `EndSearch` | busca |
| Trechos com vídeo: eventos `tns1:RecordingHistory/Track/State` (`IsDataPresent`) | `FindEvents`, `GetEventSearchResults` | busca |
| Endereço RTSP da reprodução | `GetReplayUri` (RTP-Unicast, RTSP) | reprodução |

- **Login:** se o aparelho responder 401 com desafio Digest no HTTP, o
  pedido é repetido uma vez com o Digest do HTTP (RFC 7616), que o ONVIF
  Core também prevê; Basic nunca.
- **Sem `GetCapabilities`:** tenta a mídia no serviço do dispositivo.
- **Fontes da busca e da reprodução:** especificações públicas ONVIF
  Search Service, Replay Control Service e Streaming (reprodução por RTSP:
  `Require: onvif-replay` em DESCRIBE, SETUP e PLAY; `Range:
  clock=AAAAMMDDTHHMMSSZ-…Z` no PLAY; horas em UTC). Se o filtro de tópico
  do `FindEvents` for recusado, o Visor busca sem ele e filtra.
- **Media2:** `GetStreamUri` leva só `Protocol` (`RTSP`) e `ProfileToken`, e
  a resposta traz `Uri` direto (sem `MediaUri`); o mesmo no
  `GetSnapshotUri`.
- **`visor diagnosticar --onvif`:** só o ONVIF, um login; mostra os
  serviços, a quantidade de perfis da mídia antiga e do Media2 e o início
  das respostas cruas.
- **Gravadores Hikvision** (fontes públicas do fabricante, sem NDA; não
  versionadas, só os fatos):
  - [H1] "Network/Digital Video Recorder Communication Matrix", Baseline,
    2020-04-29 (tem aviso de copyright: não reproduzir o documento);
  - [H2] "Network Video Recorder User Manual", UD39403B, firmware 4.83.000,
    2024-08-24 (manual da tela local).
  - Web/API em TCP 80, login usuário/senha com MD5 (Digest), ligado de
    fábrica [H1]; HTTPS 443 desligado de fábrica [H1].
  - RTSP em TCP 554, login com MD5 (Digest), ligado de fábrica [H1]; a
    autenticação do RTSP e a do HTTP podem ser Digest ou Basic, e o
    fabricante recomenda Digest [H2] 7.4.
  - Descoberta ONVIF (UDP 3702) **desligada de fábrica** [H1]. O ONVIF
    roda sobre o serviço HTTP: desligar o HTTP derruba o ONVIF e o ISAPI
    [H2] 7.4. O passo a passo de ligar o ONVIF não está em [H2]: fica na
    interface web do gravador.
  - Nenhuma das duas fontes traz os caminhos RTSP próprios do fabricante:
    o Visor usa os que o ONVIF (`GetStreamUri`) indicar.
- **Por quê:** em firmware antigo, a senha do ONVIF pode ser separada da do
  sistema ([A], "Cybersecurity Recommendations": *"On older IP Camera
  firmware, the ONVIF password does not change when you change the
  system's password"*).

## Ensaios no gravador de teste

Anotar modelo, firmware, data e o que foi confirmado. Há dois gravadores de
teste: um antigo e um novo.

- **2026-12-14, gravador de teste antigo (modelo e firmware a anotar):** o
  cadastro parou no primeiro pedido (`getDeviceType`) com
  `ErrorID=0, Detail=Invalid Authority!`; a senha foi aceita. Levou ao
  cadastro tolerante acima. Falta confirmar com que usuário/grupo foi e se o
  resto funciona.
- **Mesmo dia, mesmo gravador:** todos os pedidos da API
  HTTP, inclusive os de reserva, voltam `Invalid Authority`. A página web
  dele só abre no Internet Explorer (plugin ActiveX): firmware antigo. Sem
  login, HTTP e RTSP pedem Digest (`realm="Login to <número de série>"`,
  `opaque=""` no HTTP). Levou ao **cadastro sem CGI**: o usuário informa
  quantas câmeras há, a senha é conferida por RTSP (uma tentativa) e só o
  vídeo (ao vivo e reprodução por período) fica liberado.
- **Mesmo dia, `visor diagnosticar --legado` com o usuário `admin`**
  (senha de 8 caracteres, só letras e números): portas 80, 554 e 37777
  abertas; API HTTP `Invalid Authority`; RTSP `/cam/realmonitor` recusa o
  Digest assinado (401 de novo, mesmo nonce, já no OPTIONS); o endereço
  legado `user=…&password=…&stream=0.sdp` também pede Digest e recusa.
  Hipótese (não confirmada): a senha vale para o protocolo do plugin do
  navegador (porta 37777), mas não para os serviços com Digest. Próximo
  teste: um usuário novo no grupo admin, criado no próprio gravador, e o
  mesmo diagnóstico no gravador novo.
- **Mesmo dia, usuário novo `visor` (grupo admin) no mesmo gravador:**
  o mesmo resultado; e o `curl --digest` (cliente independente) também
  recebe `Invalid Authority`.
- **Desfecho (10:45):** a senha do usuário de operação tinha sido trocada sem
  aviso. Com a senha certa, o gravador é um **MHDX 1016** e API HTTP e RTSP
  (H.264) funcionam. **As hipóteses acima (permissão, senha só do plugin,
  configuração do aparelho) estavam erradas:** neste firmware,
  `Invalid Authority` é senha errada.
- **2026-12-14, DVR novo `iNVD 7032`:** API HTTP
  (`getDeviceType` → `type=iNVD 7032`) e RTSP `/cam/realmonitor` OK com
  Digest (realm `Login to <hash>`), vídeo **H.265** no stream principal.
  O endereço legado `user=…&password=…&stream=0.sdp` não existe: pede
  Digest. Primeiro aparelho real em que o Visor entra.
- **Gravador de teste antigo, sem login:** responde ONVIF (`GetSystemDateAndTime` OK).
- **2026-12-14, `MHDX 1016`, usuário de operação:** API HTTP
  (`type=MHDX 1016`) e RTSP `/cam/realmonitor` OK, vídeo **H.264**. ONVIF
  recusa o mesmo usuário e senha (senha do ONVIF separada, como [A] avisa).
- **Outro gravador (realm `Login to <série>…`):** todos os usuários recusados
  já na API (401). Senhas a conferir ou usuário bloqueado por tentativas.
- **2026-12-14, gravador Hikvision DS-7732NI-K4/16P:** segundo quem usa,
  aceita autenticação **Digest** comum no HTTP. Ainda não cadastrado pelo
  ONVIF; o `diagnosticar` não foi rodado nele (usa caminhos da API
  Intelbras com login, e o aparelho bloqueia depois de poucas falhas).
  Depois de ligar o ONVIF na interface web (o gravador reinicia, ~50 s
  até a porta 80 voltar), `GetSystemDateAndTime` sem login em
  `/onvif/device_service` responde 200: NTP, fuso `BRT3`, hora local =
  UTC − 3; relógio do aparelho ~2 min atrás deste computador, mesmo com
  NTP (o token do login usa a hora dele, ADR 0011).
  Cadastro pelo ONVIF **funcionou** com o usuário ONVIF criado na
  interface web. Antes, com a senha do admin, o cadastro passou do pedido
  com login e parou em "nenhuma câmera": neste aparelho, login sem os
  dados do usuário ONVIF pode não ser recusado logo, só vir sem perfis.
  Com o usuário ONVIF, o ao vivo abriu (mosaico e câmera em destaque).
  `visor diagnosticar --onvif` (firmware V4.74.210 build 240108):
  - `GetDeviceInformation` manda o modelo com a barra codificada
    (`DS-7732NI-K4%2F16P`);
  - `GetServices` lista device, media, events, PTZ, imaging e deviceIO
    (versão 2.10) e **recording, search, replay** e receiver (2.20): o
    gravador oferece busca e reprodução pelo ONVIF (Profile G). Sem Media2;
    mídia em `/onvif/media_service`, PTZ em `/onvif/ptz_service`;
  - `GetProfiles`: 58 perfis para 29 fontes de vídeo (2 por câmera),
    tokens `ProfileToken001`…, **sem a resolução do codificador** nos
    perfis; o primeiro perfil da fonte 1 dá
    `rtsp://…:554/Streaming/Unicast/channels/102`. Por isso, sem
    resolução, o Visor abre os dois streams da primeira câmera para saber
    qual é o principal (ADR 0011).
  Gravações pelo ONVIF (mesmo dia, 14:25):
  - `GetRecordings` (serviço de gravações): **29 gravações em 0,4 s**;
    `FindRecordings` (busca): só 21, em **23,7 s** (passou dos 15 s do
    limite antigo). Por isso o Visor lista primeiro pelo `GetRecordings`;
  - tokens `RecordingToken001`…, com buracos iguais aos das fontes (sem o
    004); fonte da gravação `SourceId_1`, `SourceId_5`… — **não** igual ao
    `VideoSourceToken001` do perfil: a câmera acha a gravação pelo número
    no fim (ADR 0011);
  - trilhas `VIDEO001` (Video) e `AUDIO001` (Audio) em todas;
  - `FindEvents` com o filtro `RecordingHistory/Track/State`: 30 trechos
    nas últimas 2 h em 1,8 s (gravação por evento: trechos de 1 a 10 min);
    alguns colados no mesmo segundo, que o Visor junta;
  - `GetReplayUri`: `rtsp://…:554/ONVIF/Streaming/tracks/101`.
- **2026-12-15, NVD 3116 P, firmware `V4.000.00IB001.2`
  (10/08/2022), "Versão de Segurança V2.0":** aparelho em **modo seguro**.
  `visor diagnosticar`: portas 80, 554 e 37777 abertas; **API HTTP dá 404**
  até no `getDeviceType`; RTSP `/cam/realmonitor` conecta na 554 mas dá
  timeout; ONVIF por HTTP responde **403** ("disable HTTPS in the Device
  configuration settings"). Sondagem sem senha: `http://.../ (porta 80)`
  responde 200 mas os CGI dão 404; na **443**,
  `https://.../cgi-bin/magicBox.cgi` responde **401 Digest**
  (`realm="Login to <nº de série>"`). Ou seja: a API está
  viva, só por **HTTPS**. Levou ao cadastro com auto-detecção de HTTPS (ver
  "Modo seguro" acima). Falta confirmar o vídeo: no modo seguro o RTSP puro
  (554) pode estar desligado — provável RTSP-sobre-TLS.
- **2026-12-16, mesmo NVD 3116 P, `visor diagnosticar --https`:** 443, 554 e
  37777 abertas; **322 recusa a conexão**. ONVIF por HTTPS aceita o login
  (45 perfis, sem PTZ) e `GetStreamUri` dá
  `rtsp://…:554/cam/realmonitor?channel=1&subtype=0&unicast=true&proto=Onvif&tls=true`.
  A API por HTTPS **recusou** o mesmo usuário e senha (causa em aberto).
  Depois, com `--sem-login`: a 554 conecta, mas o TLS e o RTSP puro dão
  timeout. O desafio da API é Digest comum (`qop="auth"`, sem `algorithm`,
  ou seja, MD5), que o Visor já assina.
  Sondagem sem senha: na **443**, `OPTIONS` RTSP direto no TLS (1.2) e o
  túnel RTSP sobre HTTPS (`Server: Rtsp Server/3.0`) respondem
  `RTSP/1.0 401` com Digest; na 554, silêncio para RTSP, HTTP e TLS 1.0 a 1.3.
  Com login (15:07), o RTSP na 443 **recusou** o mesmo usuário e senha que a
  API recusa, no primeiro pedido assinado; o ONVIF segue aceitando. Sem
  login, o `GetDeviceInformation` dá **401** com Digest: o ONVIF confere a
  senha, e ela vale nele. Às 15:14,
  com outra senha, a API (`type=NVD 3116 P`) e o RTSP na 443 (H.265)
  **aceitaram**, e o ONVIF recusou: o `admin` do ONVIF e o do aparelho têm
  senhas **separadas**. "ONVIF OK" não prova a senha da API, nem o contrário.
- **2026-12-17, mesmo NVD 3116 P, `visor diagnosticar --cameras --https`:**
  `getCameraAll` (`LogicDeviceManager.cgi`) respondeu ~19,5 KB com **3 câmeras
  IP** `VIP-3220-D` (PoE, portas 37777/80/443), cada uma com série, MAC,
  nome e protocolo `Private`. **Sem campo de senha** (câmeras PoE; o NVR guarda o
  segredo). Resposta em **chave=valor** (`camera[0].DeviceInfo.Address=…`), não
  JSON. Já `getCameraState` — nas 5 formas tentadas (CGI GET/POST e REST POST,
  com/sem canais) — respondeu **400 `Error / Bad Request!`**: endpoint de uma
  API mais nova, ausente neste firmware. Levou à aba "Informações" mostrar a
  lista de câmeras (sem estado online). A sonda oculta qualquer senha
  (`redigirJSON`).
- **2026-12-17, mesmo NVD 3116 P, `visor diagnosticar --config-camera --https`
  (só leitura):** confirmou os quatro grupos da tela "Configurar" no canal 1:
  - **`MotionDetect[0]`:** o aparelho declara a grade — `Col=22`, `Row=18`,
    `DetectVersion=V3.0`. A área ativa está em `MotionDetectWindow[0]`:
    `Region[0..17]` (18 linhas), todas `4194303` (= 22 colunas, grade cheia),
    `Sensitive=60`, `Threshold=5`, `Window[0..3]=0,0,8191,8191`. Há 4 janelas
    (`MotionDetectWindow[0..3]`); só a 0 estava cheia. Coexiste um
    `MotionDetect[0].Region[0..31]` de topo (esquema V3.0), todo zero — a janela
    é a que vale. **Agenda:** `EventHandler.TimeSection[dia][período]` com
    **dia 0–7** (0–6 a semana, **7 = feriado**) e período 0–5; só o período 0 de
    cada dia vinha ativo (`1 00:00:00-24:00:00`). Atenção ao fim **`24:00:00`**
    (fim do dia), que não cabe num campo de hora 00:00–23:59: o Visor mostra
    como 23:59. Ações presentes: `RecordEnable`, `SnapshotEnable`, `MailEnable`,
    `BeepEnable` (e `AlarmOutEnable`, `PtzLinkEnable`, `Dejitter`, `Delay`,
    `Level`… que o Visor não mexe).
  - **`VideoColor[0][perfil]`:** **3 perfis** (`[0][0..2]`), com
    `Brightness/Contrast/Saturation/Hue/Gamma=50`, mais `ChromaSuppress` e
    `Style=Standard`. O perfil 0 é o ativo (`TimeSection=1 …`); o Visor ajusta
    esse.
  - **`LossDetect[0]` e `BlindDetect[0]`:** `Enable=false` + `EventHandler.*`
    com a mesma estrutura de ações e agenda do movimento.

  Conclusão: os campos batem com o que o Visor lê e grava (grade 22×18 na
  janela 0, índice duplo do `VideoColor`, agenda por `TimeSection[dia][0]`).
- **2026-12-17, mesmo NVD 3116 P, `visor diagnosticar --config-camera-escrita`
  (escrita idempotente):** gravar `MotionDetect[0].MotionDetectWindow[0]`
  `.Sensitive` com o mesmo valor lido (60) respondeu **`OK`** e a releitura
  bateu — o `setConfig` desses grupos é aceito e a conferência fecha, sem mudar
  a configuração. Confirma que a tela "Configurar" grava de fato.
