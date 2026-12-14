# 0002 — Stack, licença e distribuição

**Status:** Decidido (2026-12-11)

## Decisão

- **Linguagem:** Go, só com a biblioteca padrão (brain 0003). Sem módulos
  de fora, o build não baixa nada (brain 0006).
- **Sem FFmpeg nem bibliotecas em C:** leitor DHAV, leitura de SPS/PPS e
  escritor MP4 próprios. Não há decodificação nem recodificação de vídeo:
  o vídeo é só reembalado, então a conversão é rápida e não perde
  qualidade.
- **Tela:** React + TypeScript + Vite (brain 0004), compilada para
  `internal/tela/dist` e embutida no binário (`embed.FS`). Dependências do
  front só as essenciais (React; Vite, TypeScript, Vitest e oxlint para
  desenvolver).
- **Binário:** um só, estático (`CGO_ENABLED=0`), Linux amd64 e arm64,
  gerado por `scripts/build.sh`, com `SHA256SUMS`.
- **Licença:** GPL-3.0 (decisão do usuário). Quem melhorar e distribuir
  precisa abrir o código também.
- **Nome:** `davlivre` (decisão do usuário). Não usa marca de fabricante.

## Consequências

- O `dist` da tela fica versionado, como no Argos, para `go build` funcionar
  sem Node.
- Para tocar H.265 no navegador, depende do suporte do navegador; quando
  não houver, a tela manda baixar e abrir no VLC ou no mpv.
