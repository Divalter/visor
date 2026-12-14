# davlivre

Abre e converte vídeos `.dav` exportados por gravadores de câmeras (DVR/NVR)
no Linux. É software livre (GPL-3.0), um binário só, sem instalar nada e sem
mandar nada para fora do computador.

- **`info`:** mostra os canais, o codec, a resolução, o início e o fim (hora
  do gravador), a duração, o áudio e os trechos sem gravação.
- **`converter`:** gera um **MP4 por canal**, que abre em qualquer player e
  no navegador. O vídeo não é recodificado: a conversão é rápida e a
  imagem fica igual.
- **`abrir`:** uma **tela no navegador**, só neste computador, para
  arrastar o arquivo, ver os dados, converter, assistir e baixar.

> O davlivre não confere a assinatura de autenticidade do `.dav`. Para
> isso, continua valendo o programa do fabricante (ver
> [ADR 0001](docs/decisoes/0001-sala-limpa-e-escopo.md)).

## Uso

```sh
davlivre info gravacao.dav
davlivre info --json gravacao.dav

davlivre converter gravacao.dav                 # gera gravacao-c1.mp4 ao lado
davlivre converter -o ~/Vídeos --audio *.dav     # --audio: G.711 vira .wav

davlivre abrir                                   # abre a tela no navegador
davlivre abrir gravacao.dav                      # já com o arquivo carregado
```

**Saídas:**
- **Um arquivo por canal:** `NOME-c1.mp4`, `NOME-c2.mp4`, …
- **Mudança de resolução no meio:** o resto vai para `NOME-c1-p2.mp4`.
- **Áudio:**
  - AAC vai dentro do MP4;
  - G.711 (o mais comum nos gravadores) vai para `NOME-c1.wav` com
    `--audio`, alinhado com o vídeo.

**O que é convertido:**
- **Vídeo:** H.264 e H.265.
- **Não convertidos:** MJPEG e MPEG-4 aparecem no `info`, mas não são
  convertidos.
- **H.265 no navegador:** depende do navegador; se ele não tocar, a tela
  avisa e o MP4 abre no VLC ou no mpv.

## Tela

`davlivre abrir` sobe a tela em `127.0.0.1` e abre o navegador. O endereço
mostrado no terminal **vale uma vez**.

**Onde ficam os arquivos:** os enviados pela tela e os MP4/WAV gerados nela
ficam numa pasta temporária que é **apagada ao fechar**. Use **Baixar**
antes.

**Para fechar:**
- o botão **Fechar o davlivre**;
- Ctrl+C no terminal;
- ou ela desliga sozinha depois de 30 min sem uso.

## Compilar

Precisa de Go 1.27+ e, para a tela, Node 24 com as dependências no cache do
npm.

```sh
scripts/build.sh            # gera bin/davlivre-linux-amd64 e -arm64 + SHA256SUMS
go test ./...               # testes do Go (arquivos .dav fictícios)
cd web && npm test          # testes da tela
```

`go build ./cmd/davlivre` também funciona sem Node: a tela compilada fica
versionada em `internal/tela/dist`.

## Como foi feito

- **Sala limpa:** nada do programa ou do SDK do fabricante, nem
  desmontagem. O formato está descrito em
  [docs/formato-dav.md](docs/formato-dav.md) e a API do gravador em
  [docs/api-aparelho.md](docs/api-aparelho.md), a partir de fonte pública.
- **Próxima versão (0.2.0):** acesso aos gravadores Intelbras no Linux:
  ao vivo, busca e download de gravações e PTZ
  ([ADR 0007](docs/decisoes/0007-cliente-linux-para-gravadores.md)).
  Compatível com os aparelhos; não é do fabricante nem aprovado por ele.
- **Decisões:** em [docs/decisoes/](docs/decisoes/README.md).

## Licença

GPL-3.0. Ver [LICENSE](LICENSE).
