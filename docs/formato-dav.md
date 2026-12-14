# O formato .dav (contêiner DHAV)

Este documento descreve, com palavras nossas, o que o davlivre sabe do
formato `.dav` que muitos gravadores (DVR/NVR) usam para exportar vídeo. O
código do davlivre foi escrito a partir deste texto (ADR 0001).

**De onde vêm os fatos:** do leitor DHAV do FFmpeg (`libavformat/dhav.c`,
LGPL-2.1 ou posterior, © 2018 Paul B Mahol), que é público. Dele tiramos
só a estrutura e os significados dos campos, nada do código. As escolhas
próprias do davlivre estão marcadas como **(davlivre)**.

**O que não usamos:** nenhum programa, biblioteca, SDK ou documentação
fechada de fabricante. O davlivre não abre, não desmonta e não imita
programas de fabricante.

## Visão geral

O arquivo é uma sequência de **registros**. Cada registro leva um quadro
de vídeo, um pedaço de áudio ou um dado auxiliar. Todos os inteiros são
*little-endian*.

Alguns exportadores colocam um **prefixo de 1024 bytes** que começa com o
texto `DAHUA`. Nesse caso, os registros começam no byte 1024.

## O registro

| Deslocamento | Tamanho | Campo |
|---|---|---|
| 0 | 4 | `DHAV` (marca de início) |
| 4 | 1 | tipo (abaixo) |
| 5 | 1 | subtipo |
| 6 | 1 | canal (0 = primeiro) |
| 7 | 1 | subnúmero do quadro |
| 8 | 4 | número do quadro |
| 12 | 4 | tamanho total do registro, de `DHAV` até o fim do fecho |
| 16 | 4 | data compactada (abaixo) |
| 20 | 2 | contador de milissegundos (abaixo) |
| 22 | 1 | tamanho das extensões (E) |
| 23 | 1 | soma de verificação (não usada) |
| 24 | E | extensões |
| 24+E | … | carga útil: tamanho total − 32 − E bytes |
| fim − 8 | 4 | `dhav` (marca de fim) |
| fim − 4 | 4 | o tamanho total de novo |

**Tipos:**
- `0xFD`: quadro-chave de vídeo;
- `0xFC`: outros quadros de vídeo;
- `0xF0`: áudio;
- `0xF1`: dado auxiliar, ignorado.

A carga de vídeo H.264/H.265 vem no formato *Annex B*: as unidades NAL vêm
separadas por `00 00 01` ou `00 00 00 01`. O quadro-chave costuma trazer os
conjuntos de parâmetros (VPS/SPS/PPS).

## Extensões

Uma atrás da outra; o primeiro byte diz qual é, e o tamanho é fixo por tipo.

| Código | Tamanho | Conteúdo |
|---|---|---|
| `0x80` | 4 | largura = 8 × byte 2; altura = 8 × byte 3 |
| `0x81` | 4 | codec de vídeo no byte 2; quadros por segundo no byte 3 |
| `0x82` | 8 | largura (u16) no byte 4; altura (u16) no byte 6 |
| `0x83` | 4 | áudio: canais no byte 1, codec no byte 2, taxa (índice) no byte 3 |
| `0x8C` | 8 | áudio: canais no byte 2, codec no byte 3, taxa (índice) no byte 4 |
| `0x90` | 8 | sem uso aqui; visto nos registros auxiliares de um arquivo real **(davlivre)** |
| `0x88`, `0x91`, `0x92`, `0x93`, `0x95`, `0x9A`, `0x9B`, `0xB3` | 8 | conhecidas, sem uso aqui |
| `0x84`, `0x85`, `0x8B`, `0x94`, `0x96`, `0xA0`, `0xB2`, `0xB4` | 4 | conhecidas, sem uso aqui |

Um código desconhecido encerra a leitura das extensões daquele registro
(o resto é pulado).

As extensões de vídeo costumam vir só nos quadros-chave. **(davlivre)** O
último valor visto vale para os quadros seguintes do mesmo canal; o mesmo
vale para o áudio.

**Codecs de vídeo:**
- `1`: MPEG-4;
- `3`: MJPEG;
- `2`, `4` e `8`: H.264;
- `0x0C`: H.265.

**Codecs de áudio:**
- `0x07`: PCM 8 bits com sinal;
- `0x0C` e `0x10`: PCM 16 bits;
- `0x0A` e `0x16`: G.711 μ-law;
- `0x0E`: G.711 A-law;
- `0x1A`: AAC;
- `0x1F`: MP2;
- `0x21`: MP3;
- `0x0D`: ADPCM.

**Taxa de amostragem, por índice:** 0 = 8000, 1 = 4000, 2 = 8000, 3 = 11025,
4 = 16000, 5 = 20000, 6 = 22050, 7 = 32000, 8 = 44100, 9 = 48000, 10 = 96000,
11 = 192000, 12 = 64000. Um índice fora da tabela vale 8000.

**(davlivre)** Quando o arquivo não informa o codec de vídeo, o davlivre o
reconhece pelos cabeçalhos das NALs (H.264 ou H.265).

## Data e tempo

**Data compactada (32 bits):**
- segundos nos bits 0–5;
- minutos nos bits 6–11;
- hora nos bits 12–16;
- dia nos bits 17–21;
- mês nos bits 22–25;
- ano − 2000 nos bits 26–31.

É a **hora do gravador**, sem fuso: o davlivre mostra como está, sem
converter.

**Contador:** 16 bits que contam milissegundos e dão a volta a cada
65,536 s.

**(davlivre) A linha do tempo de cada canal** soma, de um registro para o
outro, a diferença do contador, com sinal: a diferença dá a volta sozinha e
aceita um registro um pouco mais antigo, como o áudio intercalado com o
vídeo. A data compactada confere: se a diferença do contador e a da data
discordarem em mais de 2 s (gravação parada, contador zerado), vale a da
data. Assim um buraco de horas vira horas no MP4, e não 65 s.

## Robustez

**(davlivre)** Como o leitor lida com problemas no arquivo:
- **Lixo entre registros:** procura o próximo `DHAV` byte a byte e conta o
  que pulou ("descartados").
- **Validação do tamanho total:** ele tem que caber o cabeçalho, as
  extensões e o fecho, e no máximo 16 MB. Fora disso, o `DHAV` achado é
  coincidência no meio dos dados.
- **Confirmação do registro:** o registro só é aceito se:
  - o fecho bate (`dhav` + o mesmo tamanho); **ou**
  - sem fecho, o registro seguinte começa exatamente logo depois, ou o
    arquivo acaba exatamente ali.

  Um registro sem fecho seguido de lixo é descartado: não há como saber se
  o tamanho era verdadeiro.
- **Registro cortado no fim do arquivo:** é descartado.
- **Canal:** é mostrado como canal + 1, para começar em 1 como no
  gravador. Confirmado com um arquivo real de um canal: canal 0 no arquivo,
  câmera "1" na legenda da imagem. Falta ver um arquivo com vários canais.

## O que um arquivo real mostrou (2026-12-11)

**(davlivre)** Amostra exportada de um gravador de laboratório (não é de
loja e não fica no repositório):
- **O arquivo:** 30 min, um canal, H.264 1920×1080 a 15 quadros/s, sem
  áudio. Não tinha o prefixo de 1024 bytes.
- **Extensões:** todos os quadros de vídeo trazem `0x80` e `0x81`, não só
  os quadros-chave.
- **Registros auxiliares (`0xF1`), pulados sem prejuízo:**
  - **subtipo 0:** um por quadro de vídeo, com um JSON de estado da câmera
    (ex.: foco). Traz a extensão `0x90`;
  - **subtipo 6:** um a cada quadro-chave, começa com `TEXT` e leva um
    texto curto (o nome do fabricante: marca d'água);
  - **subtipo 9:** de tempos em tempos, 54 bytes binários de significado
    desconhecido.
- **Fim do arquivo:** depois do último registro vêm ~80 KB de `0xFF` (o
  gravador completa o bloco). O leitor conta isso como **enchimento**, não
  como trecho estragado. O mesmo `0xFF`/`0x00` no meio do arquivo continua
  sendo descarte.
- **Resultado:** o MP4 gerado tocou no Chromium em 1920×1080, sem quadro
  perdido. O relógio que o gravador escreve na imagem bateu com o tempo do
  vídeo (aos 10:00 a imagem marca 12:10:00; aos 29:50, 12:29:50).

## Saída em MP4

**(davlivre)**
- **Um MP4 por canal:** o vídeo começa no primeiro quadro-chave que tenha os
  conjuntos de parâmetros.
- **Conjuntos de parâmetros:** vão para a descrição da faixa (`avcC` ou
  `hvcC`) e saem das amostras, com os delimitadores (AUD).
- **Mudança de resolução ou de parâmetros:** começa outra parte
  (`-p2.mp4`).
- **Índice na frente** (`moov` antes do `mdat`), para o navegador tocar
  sem baixar tudo.
- **Áudio AAC:** entra no MP4, sem o cabeçalho ADTS.
- **G.711 e PCM:** vão para um `.wav` à parte, com silêncio nos buracos.
- **B-frames:** o arquivo não traz o tempo de apresentação separado do de
  decodificação. O MP4 sai sem `ctts`, o que serve para a câmera comum, que
  não usa B-frames.
