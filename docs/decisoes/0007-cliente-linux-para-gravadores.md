# 0007 — Escopo: cliente Linux para gravadores Intelbras

**Status:** Decidido (2026-12-14). Revê em parte a [0001](0001-sala-limpa-e-escopo.md).

## Contexto

O objetivo real do projeto é acessar e controlar os gravadores
(DVR/NVR) Intelbras no Linux. O programa do fabricante para isso só
existe para Windows, e os termos dele proíbem engenharia reversa. Abrir o
`.dav` exportado (a primeira versão) é só uma parte do problema.

O aparelho já oferece por padrão aberto tudo o que um cliente precisa
(RTSP, API HTTP pública e o `.dav`). Então o caminho é entender como o
**aparelho** funciona e fazer o nosso, sem olhar o programa do fabricante.

## Decisão

- **Escopo:** cliente Linux compatível com gravadores Intelbras:
  - cadastrar gravadores (cofre, [0006](0006-cofre-de-gravadores.md));
  - ver as câmeras ao vivo;
  - buscar gravações por canal e horário, baixar e assistir;
  - PTZ;
  - gravar trechos ao vivo em MP4;
  - abrir e converter `.dav` (o que a 0.1.0 já faz).
- **A sala limpa continua** (como na 0001):
  - nada do programa ou do SDK do fabricante entra no projeto nem é usado
    para escrevê-lo: nem código, nem binário, nem desmontagem, nem tráfego
    capturado do programa do fabricante;
  - fontes permitidas: padrões abertos (RFCs), documentação pública do
    fabricante, leitores livres publicados (como o do FFmpeg) e ensaios com
    o nosso gravador de teste.
- **Nomes e marcas (muda a 0001):**
  - pode dizer "compatível com gravadores Intelbras" (e citar o fabricante
    onde for preciso para identificar o aparelho ou o formato);
  - nunca usar o nome, o logotipo, os ícones ou a aparência do programa do
    fabricante, nem dar a entender que o davlivre é dele ou aprovado por ele.
- **Continua fora:** conferir a assinatura do `.dav`, nuvem/P2P e qualquer
  recurso que só exista pelo SDK.

## Consequências

- A tela (0004) passa a ter duas partes: arquivos `.dav` e gravadores.
- A próxima versão é a 0.2.0 (gravadores); a 0.1.0 (só `.dav`) pode sair
  antes, se a publicação for aprovada.
- Cada fato novo do aparelho vai para `docs/api-aparelho.md` com a fonte,
  como os do formato vão para `docs/formato-dav.md`.
