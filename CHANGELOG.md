# Mudanças

## 0.2.0 (em andamento)

Cliente Linux para gravadores Intelbras (ADR 0007).

- **Pronto, com testes, ainda fora da tela e do CLI:**
  - cliente RTSP (H.264/H.265, Digest/Basic) e ao vivo no navegador por MP4
    fragmentado; gravação de trechos em MP4;
  - API HTTP do gravador: identificação, canais, relógio, foto, busca e
    download de gravações, PTZ (ADR 0005);
  - cofre cifrado dos gravadores cadastrados (ADR 0006);
  - gravador fictício para ensaios.
- **Falta:** ligar na tela e no CLI; fonte pública de cada endpoint em
  `docs/api-aparelho.md`; ensaio num gravador real.

## 0.1.0 (não publicada)

Primeira versão.

- **Comandos:**
  - `davlivre info`: canais, codec, resolução, início e fim, duração, áudio,
    trechos sem gravação e bytes ignorados; com `--json`.
  - `davlivre converter`: um MP4 por canal (H.264/H.265, AAC dentro). Com
    `--audio`, o G.711/PCM vai para um `.wav` alinhado.
  - `davlivre abrir`: tela local para abrir, converter, assistir e baixar.
- **O leitor do `.dav` tolera:**
  - o prefixo de 1024 bytes;
  - lixo entre registros;
  - registro sem fecho;
  - arquivo cortado.
- **Buracos na gravação:** viram tempo no MP4. Mudança de resolução gera uma
  parte nova.
- **Enchimento:** `0xFF`/`0x00` no fim do arquivo conta como enchimento, não
  como trecho estragado. A extensão `0x90` entrou na tabela.
- **Progresso:** a barra do `converter` só aparece no terminal.
- **Ensaio:**
  - H.264 real, gerado pelo navegador e embrulhado em `.dav` fictício,
    tocou inteiro no Chromium, com tempos certos;
  - `.dav` real de gravador de laboratório (30 min, 1080p, H.264): o MP4
    tocou e o relógio na imagem bateu com o tempo do vídeo.
- **Falta:** ensaio com H.265, com áudio e com vários canais.
