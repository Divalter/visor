# 0003 — Áudio: AAC no MP4, G.711/PCM num WAV à parte

**Status:** Decidido (2026-12-11)

## Contexto

Os gravadores costumam gravar áudio em G.711 (μ-law ou A-law). O MP4 até
aceita G.711, mas os navegadores não tocam, e muitos players também não.

## Decisão

- **AAC:** entra no próprio MP4, sem o cabeçalho ADTS e com a configuração
  tirada dele.
- **G.711 e PCM:** com `--audio` (na tela, o interruptor "Gerar o áudio em
  .wav", ligado por padrão), viram um `.wav` PCM 16 bits ao lado do MP4.
  - **Alinhamento:** o WAV começa no mesmo instante do vídeo.
  - **Buracos:** viram silêncio, até 10 min por buraco.
  - **Sem `--audio`:** a conversão avisa que há áudio e não o gera.
- **MP2, MP3 e ADPCM:** não são convertidos nesta versão (aviso).

## Por que não recodificar o G.711 para AAC

Exigiria um codificador AAC: biblioteca em C ou um codificador próprio, o
que é grande demais para a primeira versão. O WAV resolve "ouvir o áudio",
e quem quiser juntar tudo num arquivo só usa uma ferramenta de edição.
