# 0017 — Configurar a câmera (movimento, imagem, alertas)

## Contexto

O Visor já lê a identificação da câmera (ADR 0016) e grava a sobreposição no
gravador (ADR 0015). Faltava **configurar a câmera**: ligar e ajustar a
detecção de movimento, mexer na imagem (brilho, contraste…) e nos alertas de
perda de vídeo e câmera obstruída. Num NVR, o gravador repassa o ajuste à
câmera IP; é o único caminho possível, já que as câmeras PoE ficam numa rede
isolada (ensaio de 2026-12-17) e não respondem direto.

Tudo isso está no mesmo `configManager.cgi` da API HTTP pública (ADR 0005/0008),
em grupos que o leitor livre e a documentação pública descrevem — segue a sala
limpa (ADR 0001/0007). Campos e fontes em `docs/api-aparelho.md`
("Configuração da câmera").

## Decisão

- Botão **"Configurar"** no modo tela cheia da câmera (ao lado de
  "Sobreposição"), que abre o painel `web/src/ConfigCamera.tsx`. A primeira aba,
  **Câmera**, mostra os dados da câmera IP (nome, IP, modelo, série, MAC,
  protocolo, ligação) lidos de `getCameraAll` (guardados no cofre; lê do
  gravador se não houver) e um atalho **"Abrir a câmera no navegador"**
  (`http://IP`). Para câmera PoE, na rede interna do gravador, avisa que o
  acesso direto pode não abrir. As outras três abas configuram de fato:
  - **Movimento** (`MotionDetect[ch]`): liga/desliga, sensibilidade (0–100),
    ações ao detectar (gravar, foto, e-mail, bipe), agenda semanal (um período
    por dia) e **área de detecção** — grade 22×18 pintável, cada linha gravada
    como bitmask inteiro em `MotionDetectWindow[0].Region[r]`.
  - **Imagem** (`VideoColor[ch][0]`, perfil de dia): brilho, contraste,
    saturação, matiz e gama (0–100).
  - **Alertas** (`LossDetect[ch]`, `BlindDetect[ch]`): liga/desliga e ações.
- Lê os quatro grupos de uma vez, edita e **grava só o que mudou** (diff por
  chave), como a sobreposição. O que o aparelho não tiver (chave ausente) não
  aparece e não é gravado.
- Backend: os grupos `MotionDetect`, `LossDetect`, `BlindDetect` e `VideoColor`
  entram na lista `aparelho.Grupos`. Nenhum é "arriscado" (ADR 0008) — não
  corta o acesso ao gravador —, então gravam sem a confirmação extra.
- A validação de chave (`chaveValida`) passou a aceitar **índices seguidos**
  (`VideoColor[0][0]`, `TimeSection[0][0]`), que esses grupos usam.

## Consequências

- Nada aqui lê nem grava senha; segue valendo que senha só vive no cofre
  cifrado (ADR 0006).
- A grade de movimento assume 22 colunas (bitmask de 22 bits, confirmado no
  ensaio) e tantas linhas quantas o aparelho listar em `Region[r]`.
- A agenda edita um período por dia (`TimeSection[dia][0]`) e não mexe nos
  outros períodos, para não apagar agendas mais finas feitas por fora.
- Só pela API HTTP (Intelbras). Pelo ONVIF o botão não aparece.
- **Dois caminhos para o painel:** o botão na câmera em tela cheia e, no
  Configurar do gravador, a aba Câmeras — cada câmera tem “Detecção, imagem e
  alertas…”. O painel é o mesmo `ConfigCamera` (modal arrastável pela barra do
  título).
- **Vídeo ao vivo no painel:** a aba Câmera mostra a imagem ao vivo junto dos
  dados; a área de detecção é a grade desenhada **por cima do vídeo ao vivo**
  (reaproveita o componente `Camera` como moldura, com a grade por `position:
  absolute`), para marcar a região olhando a cena.
- **Ficha da câmera inline:** o componente `DadosCamera` (ficha da câmera IP +
  atalho de acesso) é reutilizado na aba Câmeras do Configurar do gravador, ao
  lado da codificação, para ver os dados sem abrir o painel.

## Ensaio (2026-12-17, NVD 3116 P)

Leitura dos quatro grupos no gravador de teste (só leitura, via
`visor diagnosticar --config-camera`) confirmou os campos (detalhes em
`docs/api-aparelho.md`): grade 22×18 na `MotionDetectWindow[0]` (o aparelho
ainda declara `Col=22`/`Row=18`), `VideoColor` com índice duplo, agenda por
`TimeSection[dia][período]`. Ajustes a partir do ensaio:

- A agenda tem **8 dias (0–7)**: 0–6 a semana e **7 = feriado**. O Visor edita
  só os 7 dias da semana (período 0 de cada), sem tocar no feriado.
- O fim do dia vem como **`24:00:00`**; o campo de hora (00:00–23:59) mostra
  **23:59**, e um dia inteiro continua um dia inteiro.
- `VideoColor` tem 3 perfis; o Visor ajusta o perfil 0 (ativo).

A **gravação** foi confirmada no mesmo aparelho (ensaio de escrita idempotente,
`visor diagnosticar --config-camera-escrita`): `setConfig` da sensibilidade
respondeu `OK` e a releitura bateu, sem mudar a configuração. A tela grava
nesses grupos como esperado.
