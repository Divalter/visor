# 0004 — Tela local no navegador, só neste computador

**Status:** Decidido (2026-12-11)

## Contexto

O usuário escolheu "linha de comando + tela local": o mesmo binário
oferece os comandos e uma tela no navegador (`davlivre abrir`).

Qualquer servidor HTTP local pode ser alcançado por outros usuários da
mesma máquina e, pelo navegador, por páginas de outros sites (CSRF,
religação de DNS). Os vídeos são de câmera de segurança: o cuidado tem
que ser o de dado sensível.

## Decisão

- **Endereço:** só `127.0.0.1`, em porta livre aleatória (ou `--porta`).
  Outro endereço é recusado no início.
- **Entrada:** o endereço que o davlivre mostra leva um token aleatório de
  **uso único**.
  - Na primeira visita, ele é trocado por um cookie de sessão (`HttpOnly`,
    `SameSite=Strict`) e deixa de valer. Assim o endereço que passou pela
    linha de comando do `xdg-open` não serve para mais ninguém.
- **Pedidos:**
  - **cabeçalho `Host`:** tem que ser exatamente o endereço da tela, contra
    religação de DNS;
  - **`Origin`:** se vier, tem que ser o da tela;
  - **pedidos que mudam algo:** exigem o cabeçalho `X-Davlivre: 1`, que
    outra origem não consegue mandar sem pré-autorização.
- **Página:**
  - CSP só com `'self'` (e `blob:` em `media-src`, para o vídeo ao vivo
    por Media Source Extensions);
  - nada de fora: sem CDN e sem fontes externas;
  - `X-Frame-Options: DENY`;
  - `nosniff`;
  - `no-referrer`.
- **Arquivos:**
  - **o que é aberto pela linha de comando:** é lido no lugar, sem cópia;
  - **o que é enviado pela tela:** é copiado para uma pasta temporária
    própria (`davlivre-tela-*`), assim como os MP4/WAV gerados;
  - **ao fechar:** a pasta inteira é apagada (botão "Fechar o davlivre",
    Ctrl+C ou desligamento por ociosidade).
- **Ociosidade:** a tela desliga depois de 30 min sem uso, sem aba aberta
  e sem conversão em andamento.
- **Envio do arquivo:** vai no corpo do pedido, direto para o disco (sem
  multipart), para aguentar arquivos de vários GB.

## Consequências

- **Fechar a tela apaga os MP4 gerados nela:** o usuário precisa usar
  "Baixar" antes de fechar. Quem quer os arquivos numa pasta fixa usa
  `davlivre converter -o PASTA`.
- **Outra aba:** o endereço não abre uma segunda aba (o token já foi
  usado). Uma tela nova pede rodar o comando de novo.
- **Gravadores (ADR 0007):** a senha dos gravadores fica no servidor da tela;
  o navegador só recebe o cadastro sem a senha. O vídeo ao vivo vem numa
  só conexão por aba, com as câmeras multiplexadas. Os trechos gravados ao
  vivo vão para `~/Vídeos/davlivre` e **ficam** ao fechar a tela; com
  gravação em curso ou vídeo aberto, a tela não desliga por ociosidade.
