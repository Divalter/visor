# 0010 — O projeto passa a se chamar Visor

**Status:** Decidido (2026-12-14)

## Contexto

O projeto nasceu como **davlivre**: um leitor livre de vídeos `.dav`.
Com a ADR 0007 ele virou, principalmente, um cliente Linux para os
gravadores (ao vivo, busca, download, PTZ, configuração, varredura de
rede). O nome passou a contar só a parte menor da história.

## Decisão

- Nome: **Visor**. Em texto, "o Visor"; o comando, o binário, o módulo Go
  e as pastas ficam em minúsculo: `visor`.
- Continua valendo a ADR 0007: o nome não lembra o fabricante nem o
  programa dele.
- Pastas padrão: `~/.local/share/visor` (cofre e cópias de configuração) e
  `~/Vídeos/visor` (gravações e fotos). Na primeira vez, se a pasta nova
  não existir e a antiga (`davlivre`) existir, a antiga é **renomeada**
  para a nova. Nada é apagado; se a nova já existir, nada é mexido.
- A marca interna do arquivo do cofre (`DAVLIVRE-COFRE`, ADR 0006) **não
  muda**: é um identificador de formato, e trocá-la só serviria para
  recusar cofres que já existem.
- A tela lê as escolhas que o navegador lembrava com o nome antigo
  (redes da varredura, mosaico) se ainda não houver as novas.
- Mudam sem compatibilidade (nada publicado ainda): cabeçalho `X-Visor`,
  cookie `visor_sessao`, variável `VISOR_SENHA` do `diagnosticar`,
  `User-Agent: visor` no RTSP.
- `docs/formato-dav.md` mantém o nome do formato (`.dav`, DHAV): é o nome
  técnico dele.

## Consequências

- Quem já usava o davlivre só roda o binário novo: cofre e gravações vão
  junto sozinhos.
- Antes de publicar, conferir se "Visor" não colide com marca registrada
  na mesma classe (INPI) nem com outro projeto livre de mesmo nome.
- O nome do diretório do repositório e o histórico do git continuam com o
  nome antigo até a publicação.
