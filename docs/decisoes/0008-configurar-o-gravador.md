# 0008 — Configurar o gravador: um por vez, com cópia, revisão e conferência

**Status:** Decidido (2026-12-14)

## Contexto

Com o login e o vídeo funcionando nos gravadores de teste, o próximo passo
é configurá-los pelo Linux: hora (NTP, fuso, horário de verão), rede,
codificação e nome das câmeras, e protocolos (RTSP, ONVIF, SSH, UPnP,
DDNS). A API pública ([A], ver `docs/api-aparelho.md`) faz isso por
`configManager.cgi` (`getConfig`/`setConfig`). Uma configuração errada,
porém, pode tirar o gravador da rede, cortar o vídeo de outros sistemas ou
expor o aparelho na internet, e o conserto aí só é possível no local.

O acerto de hora **em lote** (vários gravadores de uma vez) fica fora do
escopo: o Visor configura um gravador por vez.

## Decisão

- **Um gravador por vez**, na aba **Configurar** do painel dele. Nada em
  lote.
- **Grupos permitidos:** `NTP`, `Locales`, `Network`, `RTSP`, `Encode`,
  `ChannelTitle`, `UPnP`, `DDNS`, `SSHD`, `UserGlobal`, `General`. Fora da
  lista, nada é lido nem gravado.
- **Ciclo de cada gravação:** ler → editar na tela → **revisar** (tabela
  "agora → vai ficar") → **cópia** do grupo inteiro em
  `<pasta do cofre>/copias/<gravador>/<hora>-<grupos>.txt` (`0600`) →
  gravar **só as chaves que mudaram** → **ler de novo e conferir**. A tela
  mostra as divergências e oferece **Desfazer** (grava os valores de antes).
- **Só chaves que o aparelho já tem:** o servidor recusa chave nova ou
  fora de padrão. Assim um erro de digitação não cria configuração solta.
- **Mudanças arriscadas pedem uma segunda confirmação** (o servidor
  responde 409 sem ela): toda a `Network` menos nome e domínio, e todo
  `RTSP`, `UPnP`, `DDNS`, `SSHD` e `UserGlobal`.
- **Senhas nunca passam:** chaves de senha (DDNS, PPPoE etc.) chegam em
  branco à tela, não podem ser gravadas por aqui e não entram na cópia.
- **IP novo:** se o IP do cadastro mudar, o Visor procura o gravador no
  IP novo (até 40 s) e só atualiza o cadastro se ele responder. Porta RTSP
  e nomes das câmeras também vão para o cadastro.
- **Hora:** "Acertar agora" grava a hora de parede deste computador
  (`setCurrentTime`) e mostra a diferença medida depois. A tela sugere o
  que funcionou em campo: NTP ligado, fuso 22 (Brasília), horário de verão
  desligado.
- **Reiniciar** pede confirmação e antes encerra as gravações em curso
  neste computador.
- **Avançado:** todas as chaves de cada grupo permitido, com as mesmas
  regras.

## Consequências

- Configurar fica tão seguro quanto dá sem acesso físico: sempre há cópia,
  revisão e conferência, e o que pode derrubar o acesso pede dois cliques
  conscientes.
- O que a API não expõe (ou o modelo não tem) simplesmente não aparece:
  os campos só surgem se a chave existir no aparelho.
- Nada foi gravado ainda num gravador real: a primeira rodada de ensaios
  deve começar por mudanças inofensivas (nome da câmera, servidor NTP).
