# 0022 — CLI de automação para gravadores

**Status:** Decidido (2026-12-19)

## Contexto

O Visor já tinha linha de comando para os arquivos `.dav` (`info`,
`converter`) e para abrir a tela (`abrir`, `diagnosticar`). Mas operar os
gravadores — descobrir na rede, listar/baixar gravações, PTZ, configurar —
só dava pela tela. Como o Visor roda em Linux, expor isso na linha de comando
abre o caminho para qualquer automação do pessoal (scripts, `cron`,
integração com outros sistemas) sem SDK nem nuvem. Toda a lógica já existe em
`internal/aparelho` e `internal/descoberta`; faltava a casca de CLI.

## Decisão

Novos subcomandos, agrupados como **discover / control / operation**, sobre a
API HTTP pública (gravadores Intelbras; ONVIF fica só no `diagnosticar` e na
tela):

- **descobrir** — varre a rede (`--rede`) ou procura aparelhos ONVIF por
  multicast.
- **identificar**, **canais** — identificação e câmeras do gravador.
- **gravacoes**, **alertas** — lista o que foi gravado (e o que um alarme
  disparou), com período.
- **baixar**, **foto** — baixa um trecho `.dav` e tira uma foto.
- **ptz** — move a câmera por um tempo e para (aceita nomes em português:
  `cima`, `zoom+`, …).
- **config ler / gravar**, **hora**, **reiniciar** — configuração, relógio e
  reinício.

Quase todos aceitam `--json` para saída estável de máquina.

### Credencial (duas formas, a senha nunca em opção)

- **Ad-hoc:** `ENDEREÇO` + `--usuario`, com a senha em `VISOR_SENHA` ou
  perguntada sem eco. Sem estado, bom para scripts.
- **Pelo cofre:** `--gravador NOME`, abrindo o cofre com `VISOR_COFRE_SENHA`
  (ou perguntada). Reaproveita o que já foi importado.

A senha **nunca** vai em argumento de linha de comando (apareceria em `ps`,
no histórico do shell e nos logs), seguindo o mesmo cuidado do `diagnosticar`.

## Consequências

- **Segredos fora da saída:** `config ler` remove os campos de senha antes de
  imprimir, e `config gravar` recusa gravar campos de senha (isso fica para a
  tela). Nenhum comando imprime a senha de login. Um teste roda cada comando
  contra o gravador falso e falha se a senha aparecer na saída.
- Reinício e escrita de configuração são ações que mexem no aparelho:
  `reiniciar` exige `--confirmar`.
- Nada novo na rede nem no formato: é a mesma biblioteca da tela, agora pela
  linha de comando. Sem dependência externa (só a stdlib do Go).
- ONVIF e os gravadores sem CGI ficam de fora destes comandos (o alvo recusa
  com aviso claro).
