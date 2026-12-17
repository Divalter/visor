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
  "Sobreposição"), que abre o painel `web/src/ConfigCamera.tsx` com três abas:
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
