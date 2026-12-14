# 0001 — Sala limpa e escopo da primeira versão

**Status:** Decidido (2026-12-11). Escopo e regra de nomes revistos pela
[0007](0007-cliente-linux-para-gravadores.md).

## Contexto

Quem recebe um vídeo `.dav` exportado de um gravador (DVR/NVR) precisa do
programa do fabricante para abrir, e esse programa só existe para Windows e
macOS. O pedido foi ter uma alternativa livre para Linux.

O caminho de desmontar o programa do fabricante foi descartado:
- os termos de uso dele proíbem alterar, transformar ou reproduzir a
  tecnologia;
- por dentro, ele é uma interface por cima de um SDK fechado, que não pode
  ser redistribuído.

## Decisão

**Sala limpa:**
- **Nada do fabricante entra no projeto:** código, binários, bibliotecas,
  nomes, marcas, ícones ou textos.
- **Nada do fabricante é usado para escrever o projeto:** programas e
  documentação fechados ficam de fora.
- **O formato vem de fonte pública** (o leitor DHAV do FFmpeg, LGPL), lida
  para descrever o formato em [docs/formato-dav.md](../formato-dav.md) com
  palavras nossas. O código é escrito a partir dessa descrição, sem copiar
  trechos.
- **Teste:** só arquivos fictícios gerados pelos próprios testes, e
  arquivos `.dav` exportados de um gravador de teste. Nunca gravação de loja
  dentro do repositório.

**Escopo da primeira versão:**
- ler o `.dav` e mostrar os dados (canais, codec, resolução, início e fim,
  duração, áudio, trechos sem gravação);
- converter para MP4 (H.264 e H.265, com AAC) e o áudio G.711/PCM para WAV;
- tela local para abrir, converter, assistir e baixar.

**Fica de fora:**
- **Conferir a autenticidade do `.dav`** (a assinatura do fabricante): o
  formato da assinatura não é público. O davlivre não diz se um arquivo é
  íntegro no sentido jurídico; para isso continua valendo o programa do
  fabricante.
- **Nuvem e P2P do fabricante:** protocolo fechado.
- **Ao vivo e busca de gravações no aparelho:** vão para uma decisão
  própria. O caminho provável é RTSP mais a API HTTP dos aparelhos, sem SDK.
- **MJPEG e MPEG-4 Parte 2:** aparecem no `info`, mas não são convertidos
  (o aviso diz isso).

## Consequências

- O projeto pode ser publicado com licença livre sem risco de carregar
  código ou marca de terceiros.
- Qualquer detalhe do formato que só um arquivo real mostra (o canal +1,
  extensões novas) é confirmado com amostra de gravador de teste e
  registrado em `formato-dav.md`.
