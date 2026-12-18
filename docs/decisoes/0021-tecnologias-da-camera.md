# 0021 — Ícones de tecnologias por câmera

**Status:** Decidido (2026-12-18)

## Contexto

A câmera aparece em vários lugares da tela (Ao vivo, árvore lateral, busca,
Informações), mas em todos só pelo nome. Não dava para, de relance, saber o
que cada uma suporta: se tem PTZ, se transmite áudio, se está com detecção de
movimento ligada, se é alimentada por PoE, em que codec e resolução grava. A
[ADR 0016](0016-informacoes-do-aparelho.md) já guarda parte disso no cofre
(codec, resolução por canal; câmeras IP de um NVR), mas só na tabela de
Informações.

## Decisão

- Um componente único **`Tecnologias`** (ícones SVG próprios com _tooltip_,
  mais chips de texto para codec e resolução) mostrado **onde a câmera
  aparece**: na árvore de câmeras (que serve o Ao vivo e a busca), no rótulo
  do mosaico Ao vivo e na tabela de Informações.
- As capacidades saem do que a identificação **já lê**, sem endpoint novo e
  sem tráfego espalhado (fonte em [`docs/api-aparelho.md`](../api-aparelho.md)):
  - **Codec, resolução e áudio** do grupo `Encode` (o áudio vem na mesma
    leitura, de `AudioEnable`/`Audio.Compression`).
  - **Movimento** (detecção ligada) do grupo `MotionDetect`, uma leitura à
    parte, best-effort.
  - **PoE** de `getCameraAll` (câmeras IP de um NVR).
  - **PTZ** só quando o gravador fala ONVIF (o perfil traz o nó PTZ).
- A resolução é encurtada no chip (`1920x1080` → `1080p`, `3840x2160` → `4K`),
  com o valor cheio no _tooltip_.

## Fora do escopo (por honestidade)

- **Infravermelho** e **PTZ nos gravadores por CGI (Intelbras)** ficam de
  fora: não há fonte pública confiável para detectar esses recursos por
  câmera, e mostrar um ícone que o Visor não consegue verificar seria
  **inventar capacidade**. Entram depois, se um ensaio no gravador de teste
  (ADR 0001/0007) der um sinal confiável.

## Consequências

- O operador vê as tecnologias de cada câmera de relance, em todo lugar, sem
  abrir Informações.
- Zero pedido novo ao aparelho além de uma leitura de `MotionDetect` na
  identificação; nada novo no cofre além dos campos `audio`/`movimento` por
  canal.
- O "movimento" reflete **detecção ligada**, não só suporte — o que casa com
  a aba Alertas ([ADR 0019](0019-alertas-gravados.md)): o ícone aponta as
  câmeras que de fato disparam alarme.
