# 0015 — Sobreposição (OSD) gravada no próprio gravador

## Contexto

Quem usa o Visor precisa escolher o que aparece sobre a imagem de cada
câmera: o nome da câmera, a data e a hora, e uma marca d'água de texto
livre. É o "OSD" (on-screen display), que fica gravado junto do vídeo.

Duas perguntas de projeto:

1. **Onde a sobreposição é desenhada?** Dava para desenhar por cima só na
   tela do Visor (sem tocar no gravador) ou mandar o gravador gravar a
   sobreposição no vídeo. A equipe quer que fique **gravada**: tem que
   aparecer na exportação e em qualquer outro cliente, não só na nossa tela.
2. **Como posicionar?** O cliente do fabricante deixa arrastar o texto livre
   pela imagem. Para não reimplementar um editor visual em cima de um vídeo
   que o navegador às vezes nem decodifica (H.265 no Linux), ficamos em
   **posições prontas por canto**.

## Decisão

- A sobreposição é **gravada no gravador**, pelo grupo de configuração
  `VideoWidget` da API HTTP pública (Intelbras; fonte e campos em
  `docs/api-aparelho.md`, seção "Sobreposição (OSD)"). Só aparelhos pela API
  HTTP têm; via ONVIF não oferecemos (o botão nem aparece).
- Três elementos, cada um com liga/desliga e um canto
  (superior/inferior × esquerdo/direito):
  - **Nome da câmera** — `ChannelTitle.EncodeBlend` + `Rect`.
  - **Data e hora** — `TimeTitle.EncodeBlend` + `Rect`, com opção "dia da
    semana" (`ShowWeek`).
  - **Marca d'água** — `UserDefinedTitle[0]`: texto livre (`Text`, `|` quebra
    em duas linhas), `EncodeBlend` + `Rect`.
- O canto vira um `Rect` ([left, top, right, bottom] em 0–8191); o texto
  ancora no canto superior-esquerdo dele. É aproximado de propósito: quem
  ajusta vê o resultado ao vivo e corrige.
- A interface é um **painel flutuante arrastável** por cima da câmera já
  aberta em tela cheia (`web/src/Sobreposicao.tsx`). Arrasta-se para o lado
  para conferir a imagem, no espírito do que a equipe já conhece. Não é um
  segundo vídeo nem um editor sobre o quadro — é só o controle.
- Grava só o que mudou (diff contra o que foi lido) e chama o mesmo caminho
  de gravação de config já existente. `VideoWidget` não é um grupo de risco
  (não mexe em rede/login), então não pede a confirmação reforçada.

## Consequências

- A sobreposição vale para qualquer cliente e para a exportação, não só para
  a tela do Visor.
- Sem editor visual livre: as posições são quatro cantos. Se um dia alguém
  pedir posição fina, dá para evoluir o mesmo painel para arrastar sobre a
  imagem, reusando as mesmas chaves `Rect`.
- Depende de o gravador expor `VideoWidget`; firmware que não exponha algum
  elemento simplesmente não mostra aquele controle.
