# 0024 — Modo demonstração (dados fictícios para capturas de tela)

**Status:** Decidido (2026-12-19)

## Contexto

Para divulgar o Visor (README, prints, apresentações) são úteis capturas de
tela da interface com gravadores, câmeras, ao vivo e gravações. Só que as telas
reais mostram **IPs, nomes de loja, séries, câmeras e credenciais** de uma
instalação de verdade — nada disso pode vazar num print. Borrar tudo depois é
trabalhoso e arriscado, e um print com valor errado passa despercebido.

O repositório já tem um gravador fictício completo (`internal/falso`): serve a
API HTTP (CGI), o RTSP e vídeo sintético (`falso.Sintetico` + `internal/amostra`),
tudo em `127.0.0.1`. É o que os testes usam no lugar de um aparelho real.

## Decisão

Um **modo demonstração**: `visor abrir --demo`.

- Sobe **3 gravadores fictícios** (`internal/falso`) — "Matriz", "Loja Centro"
  e "Depósito" — cada um com API HTTP + RTSP em portas livres de `127.0.0.1`,
  com gravações desde a véspera (com buracos) e alguns alertas recentes.
- Cada câmera mostra uma **cena desenhada por código** (`internal/cena`:
  entrada, estacionamento, caixas de mercado, estoque, doca…), codificada em
  **H.264 de verdade**, que o navegador decodifica. O vídeo dos testes
  (`falso.Sintetico`) é só casca e não toca. O codificador é o mínimo da
  norma pública (ITU-T H.264): um quadro-chave com macroblocos `I_PCM`
  (sem compressão) e quadros P só de macroblocos pulados, que repetem a
  imagem. Nenhuma imagem real entra no repositório.
- As redes mostradas no topo da tela viram uma fictícia
  (`tela.Opcoes.RedesLocais`): a rede real do computador não aparece.
- Cria um **cofre temporário já destrancado** (campo novo `tela.Opcoes.CofreAberto`),
  semeado ([ADR 0006](0006-cofre-de-gravadores.md)) com esses gravadores apontando para as portas locais. A tela entra
  **direto no app**, sem a tela de senha-mestra.
- Os gravadores já vêm com `Detalhes` preenchidos (codec H.265, resolução,
  áudio, movimento, PoE e um canal PTZ), então os **ícones de tecnologias**
  ([ADR 0021](0021-tecnologias-da-camera.md)) aparecem de cara. O gravador
  fictício devolve os mesmos dados (série, câmeras IP, codificação, hora),
  para a aba Informações não desmentir o cadastro.
- O `internal/falso` ganhou o necessário para isso: vídeo por canal
  (`QuadrosCanal`), série, lista de câmeras IP e tamanho anunciado do trecho.
- Tudo é efêmero: ao sair, os servidores caem e os arquivos temporários
  (cofre e pasta de gravações) são apagados.

Nenhum dado real é tocado: só IPs de loopback e nomes inventados. Nada vai à
rede. As "senhas" dos gravadores fictícios são `demo` e, como em qualquer tela
do Visor, **não aparecem** no estado nem na saída.

## Consequências

- As telas do README (`docs/telas/`) saem deste modo, tiradas com um
  navegador sem janela; refazê-las não depende de nenhum aparelho.
- Dá para tirar prints da interface inteira (cadastro, ao vivo, busca, alertas,
  informações) sem expor nada e sem borrar imagem.
- Não há risco de confundir com produção: o terminal avisa "modo demo" e os
  nomes são claramente fictícios.
- O modo reaproveita o `internal/falso` que já existia para testes — não entrou
  dependência nova nem nada do fabricante (sala limpa, [ADR 0001](0001-sala-limpa-e-escopo.md)).
- A tela web não sabe do modo: renderiza os dados fictícios como renderizaria
  os reais.
