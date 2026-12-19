# 0023 — Resetar o cofre quando a senha-mestra é perdida

**Status:** Decidido (2026-12-19)

## Contexto

Os gravadores cadastrados (endereço, usuário e senha) ficam num cofre cifrado
com uma senha-mestra ([ADR 0006](0006-cofre-cifrado.md)), que não é guardada
em lugar nenhum. Isso é proposital — sem a senha, ninguém lê o conteúdo. Mas
tinha um efeito ruim: **quem esquecesse a senha-mestra ficava sem conseguir
abrir o cofre e, como a tela não deixava passar dali, o Visor ficava
inutilizado**, sem uma saída clara.

## Decisão

Um recurso para **apagar o cofre e recomeçar do zero**:

- `cofre.Resetar(caminho)` apaga o arquivo do cofre (e a cópia `.anterior`).
- Na tela de **abrir o cofre**, um link **"Esqueci a senha mestra"** abre um
  aviso em vermelho e um campo onde é preciso **digitar `APAGAR`** para
  liberar o botão de apagar. Depois, a tela volta a oferecer **criar um cofre
  novo**.
- No CLI, `visor cofre resetar --confirmar`.
- O endpoint `POST /api/cofre/resetar` exige o corpo `{"confirmacao":"APAGAR"}`
  para não apagar por acidente.

**Não pede a senha-mestra de propósito:** o objetivo é justamente o caso em
que ela foi perdida. Apagar **não revela nada** — o conteúdo cifrado já é
ilegível sem a senha; só se descarta o que ninguém conseguiria abrir. O cofre
é local (só `127.0.0.1`), então o risco de alguém apagar de fora não existe.

## Consequências

- O Visor não trava mais por senha-mestra esquecida: dá para recomeçar.
- **Os cadastros somem para sempre** — endereços, usuários e senhas. Tem que
  **importar de novo** (de um JSON ou de um arquivo cifrado exportado antes,
  se houver) ou cadastrar na mão. Por isso o aviso é enfático e a confirmação,
  explícita (digitar `APAGAR`, ou `--confirmar` no CLI).
- As **gravações nos aparelhos não são afetadas** — o reset só mexe no arquivo
  local de cadastros.
- Reforça o valor de **exportar a lista** (arquivo cifrado) de vez em quando,
  como backup: depois de um reset, reimportar é instantâneo.
