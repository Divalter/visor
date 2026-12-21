# Visor

Acessa os gravadores de câmeras (DVR/NVR) no Linux — compatível com
gravadores Intelbras e, pelo ONVIF, com os de outras marcas — e abre e converte os vídeos `.dav` exportados por
eles. É software livre (GPL-3.0), um binário só, sem instalar nada e sem
mandar nada para fora do computador.

- **Gravadores (pela tela, `abrir`):** câmeras ao vivo em mosaico, PTZ, foto,
  gravação de trechos ao vivo em MP4, busca de gravações no aparelho para
  assistir ou baixar, e configuração (hora/NTP, rede, câmeras, protocolos).

- **`info`:** mostra os canais, o codec, a resolução, o início e o fim (hora
  do gravador), a duração, o áudio e os trechos sem gravação.
- **`converter`:** gera um **MP4 por canal**, que abre em qualquer player e
  no navegador. O vídeo não é recodificado: a conversão é rápida e a
  imagem fica igual.
- **`abrir`:** uma **tela no navegador**, só neste computador, para
  arrastar o arquivo, ver os dados, converter, assistir e baixar.

> O Visor não confere a assinatura de autenticidade do `.dav`. Para
> isso, continua valendo o programa do fabricante (ver
> [ADR 0001](docs/decisoes/0001-sala-limpa-e-escopo.md)).

## Telas

![Ao vivo: mosaico 3×3 com câmeras de três gravadores](docs/telas/ao-vivo.webp)

| | |
|---|---|
| **Gravadores** — cadastro no cofre cifrado e situação de cada um<br>![Gravadores](docs/telas/gravadores.webp) | **Gravações** — linha do tempo de até 4 câmeras, para assistir ou baixar<br>![Gravações](docs/telas/gravacoes.webp) |
| **Câmera** — ao vivo com PTZ, foto e gravação neste computador<br>![Câmera em foco com PTZ](docs/telas/camera.webp) | **Alertas** — gravações disparadas por movimento ou obstrução<br>![Alertas](docs/telas/alertas.webp) |
| **Informações** — o que o aparelho diz de si e das câmeras<br>![Informações](docs/telas/informacoes.webp) | Tudo aqui é **fictício**: as telas vêm do modo demonstração (`visor abrir --demo`), com gravadores inventados e cenas desenhadas por código. Nenhuma câmera real aparece. |

## Baixar

Binário pronto (um arquivo só, sem instalar nada), na página de versões:

**→ [github.com/Divalter/visor/releases/latest](https://github.com/Divalter/visor/releases/latest)**

| Arquivo | Para |
| --- | --- |
| `visor-linux-amd64` | Linux PC/servidor (x86-64) |
| `visor-linux-arm64` | Linux ARM (Raspberry Pi 64-bit e afins) |
| `visor-windows-amd64.exe` | Windows 64-bit |

No Linux (troque `amd64` por `arm64` se for o caso):

```sh
base=https://github.com/Divalter/visor/releases/latest/download
curl -LO $base/visor-linux-amd64
curl -LO $base/SHA256SUMS

sha256sum --ignore-missing -c SHA256SUMS   # confere a integridade (opcional)

chmod +x visor-linux-amd64
sudo mv visor-linux-amd64 /usr/local/bin/visor
visor versao
```

Quem usa Ansible pode instalar em lote pela role `visor`. Para compilar do
código, veja [Compilar](#compilar).

## Uso

```sh
visor info gravacao.dav
visor info --json gravacao.dav

visor converter gravacao.dav                 # gera gravacao-c1.mp4 ao lado
visor converter -o ~/Vídeos --audio *.dav     # --audio: G.711 vira .wav

visor abrir                                   # abre a tela no navegador
visor abrir gravacao.dav                      # já com o arquivo carregado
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

`visor abrir` sobe a tela em `127.0.0.1` e abre o navegador. O endereço
mostrado no terminal **vale uma vez**.

**Onde ficam os arquivos:** os enviados pela tela e os MP4/WAV gerados nela
ficam numa pasta temporária que é **apagada ao fechar**. Use **Baixar**
antes.

**Para fechar:**
- o botão **Fechar o Visor**;
- Ctrl+C no terminal;
- ou ela desliga sozinha depois de 30 min sem uso.

**Demonstração:** `visor abrir --demo` sobe gravadores fictícios (câmeras
com cenas desenhadas por código, gravações e alertas inventados) e já entra
no app, sem cadastrar nada. Serve para conhecer a interface ou tirar capturas de tela sem expor
nada real — tudo roda em `127.0.0.1` e some ao fechar.

## Gravadores

Na aba **Gravadores** da tela:

1. **Cofre:** na primeira vez, crie uma senha mestra. Endereço, usuário e
   senha de cada gravador ficam cifrados em `~/.local/share/visor/cofre`
   ([ADR 0006](docs/decisoes/0006-cofre-de-gravadores.md)). A senha mestra
   não é guardada: se esquecer, cadastre os gravadores de novo.
2. **Cadastrar:** nome, IP, portas (HTTP 80 e RTSP 554 por padrão; em modo
   seguro, tudo vai pela HTTPS, 443), usuário e
   senha. O Visor confere a senha no aparelho com **uma tentativa só**
   (para não bloquear o usuário) e lê o modelo e as câmeras. **Buscar na
   rede** varre as redes que você digitar (`192.168.1.0/24`, `192.168.1.1-50`,
   `10.*.0.0/24`, redes roteadas inclusive; até 65.536 endereços por vez)
   sem enviar senha nenhuma, lista o que parece gravador ou câmera e
   preenche o endereço; usuário e senha continuam por sua conta
   ([ADR 0009](docs/decisoes/0009-varredura-de-redes.md)).
   **Outras marcas:** escolha "Outras marcas (ONVIF)" e use a porta do
   ONVIF. Ligue antes o ONVIF no gravador e crie lá o usuário dele (em
   muitos aparelhos vem desligado e com usuários próprios). Pelo ONVIF
   funcionam ao vivo, foto, PTZ, relógio e, se o gravador oferecer, busca e
   reprodução de gravações; baixar o arquivo e configurar, ainda não
   ([ADR 0011](docs/decisoes/0011-outras-marcas-pelo-onvif.md)). Se der
   problema, `visor diagnosticar --onvif --usuario U ENDERECO` mostra o
   que o gravador responde (um login, sem a senha no relatório).
3. **Ao vivo:** mosaico de 1, 4, 9 ou 16 câmeras (stream extra, mais leve);
   clique numa câmera para vê-la no stream principal, com PTZ, foto e
   **Gravar neste computador** (vai para `~/Vídeos/visor`).
4. **Gravações no aparelho:** escolha a câmera e o período (na hora do
   gravador), assista direto ou baixe o `.dav`, que vai para a aba
   **Arquivos .dav** para converter.
5. **Aba Ao vivo:** junte câmeras de vários gravadores no mesmo mosaico
   (1, 2×2, 3×3, 4×4 ou destaque 1+5) e salve a foto de todas de uma vez
   (vai para `fotos/` dentro da pasta das gravações). A lista de gravadores
   mostra quem está no ar, sem fazer login.
6. **Aba Gravações:** escolha até 4 câmeras (de gravadores diferentes, se
   quiser) e o período; a linha do tempo mostra onde há gravação. Clique
   numa faixa para assistir dali, ou assista todas juntas do mesmo horário.
7. **Configurar:** hora (acertar agora, NTP, fuso, horário de verão), rede,
   câmeras (nome e codificação), protocolos (RTSP, ONVIF, SSH, UPnP, DDNS),
   sistema (nome, reiniciar) e **Avançado** (todos os campos). Toda
   gravação mostra antes o que vai mudar, guarda uma cópia da configuração
   anterior ao lado do cofre, confere depois e oferece **Desfazer**. Rede e
   protocolos pedem uma confirmação a mais
   ([ADR 0008](docs/decisoes/0008-configurar-o-gravador.md)).

**Como fala com o gravador:** só RTSP, a API HTTP pública
([ADR 0005](docs/decisoes/0005-api-publica-dos-aparelhos.md)) e, nas
outras marcas, o ONVIF; nada de SDK nem de nuvem.

**Vídeo no navegador:** H.264 toca em qualquer navegador; H.265 depende do
navegador e da placa de vídeo. Se não tocar, a câmera avisa: mude a câmera
para H.264 em **Configurar → Câmeras** (o stream extra costuma já ser H.264).

## Automação (CLI)

Para scripts e `cron`, o mesmo programa opera o gravador pela linha de
comando (gravadores Intelbras, API HTTP), com `--json` em quase tudo. A
senha **nunca** vai em opção: vem de `VISOR_SENHA` (ad-hoc) ou
`VISOR_COFRE_SENHA` (pelo cofre), ou é perguntada sem eco
([ADR 0022](docs/decisoes/0022-cli-de-automacao.md)).

Cada comando tem ajuda própria, com opções e exemplos: `visor COMANDO -h`
(ex.: `visor ptz -h`). `visor` sem argumentos mostra a visão geral e um
"comece assim".

```sh
# Descobrir gravadores na rede (ou ONVIF por multicast, sem --rede)
visor descobrir --rede 192.168.1.0/24 --json

# Ad-hoc: endereço + usuário, senha no ambiente
export VISOR_SENHA=...                 # nunca em argumento
visor identificar 192.168.1.10 --usuario admin --json
visor canais 192.168.1.10 --usuario admin
visor gravacoes 192.168.1.10 --usuario admin --canal 1 --de 24h --json
visor alertas  192.168.1.10 --usuario admin --canal 1 --json
visor baixar   192.168.1.10 --usuario admin --caminho /mnt/dvr/.../a.dav -o a.dav
visor foto     192.168.1.10 --usuario admin --canal 1 -o foto.jpg
visor ptz      192.168.1.10 --usuario admin --canal 1 --mover cima --duracao 1s
visor config ler    192.168.1.10 --usuario admin --grupo Encode --json
visor config gravar 192.168.1.10 --usuario admin Encode[0].MainFormat[0].Video.FPS=15
visor hora     192.168.1.10 --usuario admin --acertar
visor reiniciar 192.168.1.10 --usuario admin --confirmar

# Pelo cofre: referencia um gravador salvo pelo nome
export VISOR_COFRE_SENHA=...
visor gravacoes --gravador "Loja Centro" --canal 1 --json

# Esqueceu a senha mestra? Apaga o cofre e recomeça (perde os cadastros)
visor cofre resetar --confirmar
```

As senhas de configuração são sempre ocultadas na saída, e o
`config gravar` recusa campos de senha (use a tela para isso).

Se esquecer a **senha mestra** do cofre, dá para recomeçar: na tela de abrir
o cofre há **"Esqueci a senha mestra"**, ou no terminal `visor cofre resetar
--confirmar`. Apaga os cadastros (reimporte depois) sem revelar nada; as
gravações nos aparelhos ficam intactas.

### Exemplos de saída

Dados fictícios, só para mostrar o formato.

```console
$ visor descobrir --rede 192.168.1.0/24
192.168.1.10	portas [80 554]	Login to NVD1408
192.168.1.23	portas [80 554]	Login to MHDX1116

$ visor identificar 192.168.1.10 --usuario admin
Endereço:   192.168.1.10
Modelo:     NVD 1408
Fabricante: Intelbras
Firmware:   4.000.0000000.5
Série:      ABC1234567
Relógio:    2026-12-18 08:00:00 (-92s em relação a este computador)
Câmeras:    4

$ visor canais 192.168.1.10 --usuario admin
 1	Entrada
 2	Estacionamento
 3	Caixa
 4	Estoque

$ visor gravacoes 192.168.1.10 --usuario admin --canal 1 --de 24h
2026-12-18 08:00:00	5m0s	/mnt/dvr/2026-12-18/001/dav/08.00.00-08.05.00.dav
2026-12-18 08:05:00	5m0s	/mnt/dvr/2026-12-18/001/dav/08.05.00-08.10.00.dav

$ visor alertas 192.168.1.10 --usuario admin --canal 1 --de 24h
2026-12-18 08:42:00	1m0s	/mnt/dvr/2026-12-18/001/dav/08.42.00-08.43.00.dav	VideoMotion
```

Com `--json`, a saída vira dado de máquina (bom para `jq`, scripts, etc.):

```console
$ visor gravacoes 192.168.1.10 --usuario admin --canal 1 --de 24h --json
[
  {
    "canal": 1,
    "inicio": "2026-12-18T08:00:00Z",
    "fim": "2026-12-18T08:05:00Z",
    "caminho": "/mnt/dvr/2026-12-18/001/dav/08.00.00-08.05.00.dav",
    "tamanho": 5242880,
    "tipo": "dav"
  },
  {
    "canal": 1,
    "inicio": "2026-12-18T08:42:00Z",
    "fim": "2026-12-18T08:43:00Z",
    "caminho": "/mnt/dvr/2026-12-18/001/dav/08.42.00-08.43.00.dav",
    "tamanho": 1048576,
    "tipo": "dav",
    "evento": "VideoMotion"
  }
]
```

## Windows

O mesmo programa também sai para Windows (`visor-windows-amd64.exe`,
[ADR 0012](docs/decisoes/0012-executavel-windows.md)). Não tem instalador:
dê dois cliques no `.exe` (ou arraste um `.dav` sobre ele) e a tela abre no
navegador; a janela preta precisa ficar aberta enquanto usa. O cofre fica
em `%LOCALAPPDATA%\visor\cofre` e os trechos gravados em
`%USERPROFILE%\Videos\visor`. O executável não é assinado: na primeira
vez o Windows avisa ("O Windows protegeu o computador" → **Mais
informações** → **Executar assim mesmo**). O foco continua no Linux.

## Compilar

Precisa de Go 1.27+ e, para a tela, Node 24 com as dependências no cache do
npm.

```sh
scripts/build.sh            # gera bin/visor-linux-amd64, -arm64, visor-windows-amd64.exe + SHA256SUMS
go test ./...               # testes do Go (arquivos .dav fictícios)
cd web && npm test          # testes da tela
```

`go build ./cmd/visor` também funciona sem Node: a tela compilada fica
versionada em `internal/tela/dist`.

## Como foi feito

- **Sala limpa:** nada do programa ou do SDK do fabricante, nem
  desmontagem. O formato está descrito em
  [docs/formato-dav.md](docs/formato-dav.md) e a API do gravador em
  [docs/api-aparelho.md](docs/api-aparelho.md), a partir de fonte pública.
- **Versão 0.2.0:** acesso aos gravadores Intelbras no Linux: ao vivo,
  busca e download de gravações, PTZ e configuração
  ([ADR 0007](docs/decisoes/0007-cliente-linux-para-gravadores.md)); outras
  marcas pelo ONVIF ([ADR 0011](docs/decisoes/0011-outras-marcas-pelo-onvif.md));
  executável para Windows ([ADR 0012](docs/decisoes/0012-executavel-windows.md)).
  Compatível com os aparelhos; não é do fabricante nem aprovado por ele.
- **Decisões:** em [docs/decisoes/](docs/decisoes/README.md).

## Licença

GPL-3.0. Ver [LICENSE](LICENSE).
