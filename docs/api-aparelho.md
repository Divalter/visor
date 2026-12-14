# Como o davlivre fala com o gravador

Fatos da API HTTP e do RTSP dos gravadores, cada um com a fonte
(ver [ADR 0005](decisoes/0005-api-publica-dos-aparelhos.md)). Só entra
aqui o que vem de documentação pública, de padrão aberto ou de ensaio no
nosso gravador de teste. Nunca do programa ou do SDK do fabricante.

## Endpoints em uso

| Para quê | Endpoint | Fonte |
|---|---|---|
| Tipo do aparelho | `magicBox.cgi?action=getDeviceType` | **pendente** |
| Série e versão | `magicBox.cgi?action=getSystemInfo` | **pendente** |
| Nomes dos canais | `configManager.cgi?action=getConfig&name=ChannelTitle` | **pendente** |
| Relógio | `global.cgi?action=getCurrentTime` | **pendente** |
| Foto | `snapshot.cgi?channel=N` | **pendente** |
| Busca de gravações | `mediaFileFind.cgi` (`factory.create`, `findFile`, `findNextFile`, `close`, `destroy`) | **pendente** |
| Download | `RPC_Loadfile/<caminho>` | **pendente** |
| PTZ | `ptz.cgi?action=start\|stop&channel=N&code=...` | **pendente** |

**Pendente:** registrar, para cada linha, o documento público (título,
versão e seção) de onde o endpoint saiu.

## Autenticação

- Digest (RFC 7616/2617) no HTTP e no RTSP; Basic só em firmware que não
  oferece outra coisa. Fonte: as RFCs e ensaio.

## Vídeo

- RTSP (RFC 2326), RTP (RFC 3550), H.264 (RFC 6184), H.265 (RFC 7798).

| Para quê | Caminho RTSP | Fonte |
|---|---|---|
| Ao vivo | `/cam/realmonitor?channel=N&subtype=0\|1` (0 = principal, 1 = extra) | **pendente** |
| Reprodução | `/cam/playback?channel=N&subtype=0&starttime=AAAA_MM_DD_hh_mm_ss&endtime=...` | **pendente** |

## Ensaios no gravador de teste

Nenhum ainda. Anotar modelo, firmware, data e o que foi confirmado.
