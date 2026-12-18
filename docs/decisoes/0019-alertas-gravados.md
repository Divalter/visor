# 0019 — Alertas gravados (gravações por evento)

**Status:** Decidido (2026-12-18)

## Contexto

A [ADR 0017](0017-configurar-a-camera.md) deixou configurar a detecção da
câmera (movimento, obstrução/`BlindDetect`, perda/`LossDetect`) e ligar a
gravação por evento (`EventHandler.RecordEnable`). Mas não havia **onde rever**
o que esses alarmes gravaram: o operador teria de caçar na busca normal, sem
saber qual trecho foi um alerta nem de que tipo.

## Decisão

- Uma aba **Alertas** por gravador, ao lado de Ao vivo / Gravações /
  Configurar. Mostra só as gravações que um alarme disparou, com seletor de
  câmera, período (padrão: últimas 24 h) e filtro por tipo.
- Reaproveita o **mesmo `mediaFileFind`** da busca, com o filtro
  `condition.Flags[0]=Event`; o evento de cada trecho vem em
  `items[i].Events[0]` (fonte em [`docs/api-aparelho.md`](../api-aparelho.md)).
  Assistir e baixar funcionam como na busca de gravações.
- Os códigos conhecidos são traduzidos (`VideoMotion` → "Movimento",
  `VideoBlind` → "Obstrução (câmera cega)", `VideoLoss` → "Perda de vídeo"
  etc.); **qualquer outro** aparece com o código cru, sem esconder o alerta.
- **Só nos gravadores Intelbras (API HTTP).** Pelo ONVIF e nos aparelhos sem
  CGI o filtro por evento não existe, então a aba não aparece neles e o
  endpoint recusa o pedido.

## Consequências

- O que a detecção grava fica fácil de rever, no mesmo lugar em que se liga a
  detecção.
- Os **códigos exatos de evento** variam por firmware; os traduzidos cobrem os
  comuns e o resto aparece cru. Vale confirmar por ensaio no gravador de teste
  quais códigos este parque usa e ampliar a tradução conforme aparecerem.
- Nada de novo no cofre nem na rede: é a mesma busca, com um filtro a mais.
