# Mudanças

## 0.18.0 (2026-12-21)

- **Modo demonstração (`visor abrir --demo`):** sobe gravadores fictícios
  (Matriz, Loja Centro, Depósito) e já entra no app com um cofre temporário
  destrancado. Cada câmera mostra uma cena desenhada por código (entrada,
  estacionamento, caixas, estoque, doca…) em H.264 de verdade, com gravações
  e alertas inventados. Serve para conhecer a interface ou tirar prints sem
  expor nada real (IPs, redes, nomes, câmeras, senhas) — tudo roda em
  `127.0.0.1` e é apagado ao sair. ADR 0024.
- **README:** seção **Telas**, com capturas da interface tiradas do modo
  demonstração (`docs/telas/`).
- **Lista de câmeras:** quando não cabem na linha, os ícones de tecnologias
  descem para baixo do nome em vez de cortá-lo.

## 0.17.0 (2026-12-19)

- **Resetar o cofre (senha-mestra perdida):** se você esquecer a senha mestra,
  o Visor não trava mais. Na tela de abrir o cofre há **"Esqueci a senha
  mestra"**, que apaga o cofre e recomeça do zero (confirmando com `APAGAR`);
  no CLI, `visor cofre resetar --confirmar`. Os cadastros somem (tem que
  importar/cadastrar de novo), mas apagar não revela nada e as gravações nos
  aparelhos não são afetadas. ADR 0023.
- **README:** seção **Baixar** com o binário pronto (Linux amd64/arm64 e
  Windows) pela página de releases e conferência por SHA256, e **exemplos de
  saída** dos comandos de automação (com dados fictícios).

## 0.16.0 (2026-12-19)

- **CLI de automação dos gravadores:** novos subcomandos para scripts e
  `cron` (gravadores Intelbras, API HTTP), com `--json` em quase tudo:
  `descobrir`, `identificar`, `canais`, `gravacoes`, `alertas`, `baixar`,
  `foto`, `ptz`, `config ler`/`gravar`, `hora` e `reiniciar`. O gravador vem
  do endereço (com `--usuario`) ou de `--gravador NOME` no cofre; a senha
  **nunca** vai em opção — vem de `VISOR_SENHA`/`VISOR_COFRE_SENHA` ou é
  perguntada sem eco. Senhas são ocultadas na saída. Cada comando tem ajuda
  própria com exemplos (`visor COMANDO -h`) e, ao errar uma opção
  obrigatória, mostra essa ajuda. ADR 0022.

## 0.15.0 (2026-12-18)

- **Alertas gravados:** aba **Alertas** no gravador (Intelbras) que lista as
  gravações disparadas por alarme — movimento, obstrução (câmera cega), perda
  de vídeo e qualquer outro —, com filtro por tipo e por período. Dá para
  assistir ou baixar cada alerta, como na busca de gravações. Os alertas
  aparecem quando a câmera grava por detecção (aba Configurar). ADR 0019.
- **Escolher o que importar/exportar:** ao importar ou exportar a lista de
  gravadores, agora dá para marcar quais, com um **"Selecionar todos"**. Ao
  importar um arquivo cifrado, o Visor mostra a lista (nome e endereço) para
  escolher — **sem nunca expor a senha**, que não sai do servidor.
- **Tecnologias da câmera:** ícones (com dica ao passar o mouse) onde a
  câmera aparece — **PTZ**, **áudio**, **detecção de movimento**, **PoE** — e
  chips de **codec** e **resolução**. Saem do que a identificação já lê, sem
  consulta nova ao aparelho (só uma leitura a mais de `MotionDetect`).
  Infravermelho e PTZ nos gravadores Intelbras ficam para depois. ADR 0021.

## 0.14.0 (2026-12-17)

- **Pintar a área de detecção arrastando:** na grade de movimento, dá para
  apertar e arrastar o mouse para marcar (ou desmarcar) vários quadros de uma
  vez, em vez de clicar um a um.

## 0.13.0 (2026-12-17)

- **Confere o alcance ao cadastrar:** ao digitar o endereço no cadastro, o
  Visor já testa sozinho (sem login) se alcança o aparelho e mostra o que
  respondeu, sem precisar clicar em “Testar conexão”.
- **Não cadastra o mesmo gravador duas vezes:** se o endereço e a porta já
  estiverem cadastrados, o Visor avisa e aponta o gravador existente em vez de
  criar outro (sem nem bater no aparelho).

## 0.12.0 (2026-12-17)

- **Dados da câmera na própria tela de codificação:** na aba Câmeras do
  Configurar do gravador, cada câmera já mostra, ao abrir, a ficha da câmera IP
  (IP, modelo, série, MAC, protocolo, ligação) e o atalho para acessá-la — sem
  precisar abrir o painel de configuração.

## 0.11.0 (2026-12-17)

- **Configurar a câmera também pelo Configurar do DVR:** na aba Câmeras da
  configuração do gravador, cada câmera ganhou o botão “Detecção, imagem e
  alertas…”, que abre o mesmo painel de configuração da câmera. Não é mais
  preciso entrar na câmera ao vivo.
- **Ver a câmera ao vivo dentro do painel:** a aba Câmera agora mostra a
  imagem ao vivo junto dos dados, e a **área de detecção** de movimento é
  desenhada **por cima da imagem ao vivo** — dá para marcar a região olhando a
  cena de verdade. A aba Imagem também mostra a prévia ao vivo, que acompanha
  os controles de brilho, contraste, saturação e matiz (aproximação; o valor
  real vai ao gravador ao gravar).
- **Painel de configuração arrastável:** o painel Configurar pode ser movido
  pela barra do título, como a Sobreposição.
- **Correção:** o “✕” que fecha a Sobreposição voltou a funcionar (o arrastar
  do cabeçalho engolia o clique do botão).

## 0.10.0 (2026-12-17)

- **Aba "Câmera" dentro de Configurar:** o painel de configuração agora abre
  numa aba com os dados da câmera IP (nome, IP, modelo, série, MAC, protocolo e
  tipo de ligação) e um atalho **"Abrir a câmera no navegador"** para a
  interface da própria câmera. Para câmeras PoE (na rede interna do gravador),
  avisa que o acesso direto pode não abrir.

## 0.9.0 (2026-12-17)

- **Configurar a câmera:** botão "Configurar" no modo tela cheia abre um painel
  com três abas. **Movimento:** liga/desliga a detecção, sensibilidade, ações
  ao detectar (gravar, foto, e-mail, bipe), agenda semanal e a área de detecção
  numa grade pintável sobre o quadro. **Imagem:** brilho, contraste, saturação,
  matiz e gama. **Alertas:** perda de vídeo e câmera obstruída (liga/desliga e
  ações). Grava no próprio gravador, só o que mudou; num NVR o ajuste chega à
  câmera IP. Nada aqui lê ou guarda senha. (Só pela API HTTP; pelo ONVIF o botão
  não aparece.)

## 0.8.0 (2026-12-17)

- **Câmeras IP do gravador na aba Informações:** nos NVRs, a aba agora lista
  as câmeras IP ligadas ao gravador, com nome, IP, modelo, série e MAC de cada
  uma (lidos do próprio gravador). A senha das câmeras, quando o gravador a
  devolve, é ignorada — nunca é guardada nem mostrada.
- **`visor diagnosticar --cameras`:** sonda que lista as câmeras do NVR e tenta
  o estado online, para ensaio; oculta qualquer senha na saída.

## 0.7.0 (2026-12-17)

- **Informações do aparelho no cadastro:** nova aba "Informações" no painel do
  gravador, com o endereço (IP e porta), o protocolo e a identificação lida do
  próprio aparelho — fabricante, modelo, versão de hardware, firmware (com a
  data de build), número de série e endereço MAC — mais uma tabela das câmeras
  com a resolução, o codec e os FPS do stream principal. Os dados são guardados
  e aparecem mesmo com o aparelho fora do ar; a aba relê a cada abertura e tem
  botão "Atualizar". (Pelo ONVIF vêm fabricante, modelo, firmware e série.)

## 0.6.0 (2026-12-17)

- **Sobreposição (OSD) na imagem da câmera:** na câmera em tela cheia, o botão
  "Sobreposição" abre um painel flutuante (dá para arrastar para o lado e
  conferir a imagem ao vivo) que liga ou desliga o **nome da câmera**, a
  **data e hora** (com dia da semana) e uma **marca d'água** de texto livre,
  cada um em um canto à escolha. É gravado no próprio gravador, então aparece
  também na exportação e em outros clientes. Só para gravadores pela API HTTP.

## 0.5.0 (2026-12-16)

- **Abre como aplicativo, em janela própria:** o `visor abrir` agora procura
  um navegador Chromium instalado (Chrome, Chromium, Edge, Brave…) e abre o
  Visor numa janela só dele — sem abas, sem barra de endereço, com o ícone do
  Visor. Fechar a janela encerra o Visor, e encerrar o Visor (Ctrl+C ou o
  botão "Fechar") fecha a janela. Continua tudo local (`127.0.0.1`), sem
  dependência nova e sem mudar o build. Sem um Chromium instalado, cai no
  navegador padrão como antes; `--janela=false` força o navegador padrão e
  `--sem-navegador` não abre nada.
- **Vídeo de gravadores em modo seguro:** o ao vivo e a reprodução dos
  gravadores marcados "Usar HTTPS" passam a ir por RTSP sobre
  TLS na porta HTTPS (443), a mesma da API, porque neles a 554 fica muda.
  Cadastros que já existem mudam sozinhos, sem editar. `visor diagnosticar
  --https` testa o vídeo do mesmo jeito. (Num NVD 3116 P,
  o login e o pedido do ao vivo foram aceitos; falta testar a reprodução.)
- **`visor diagnosticar --sem-login`:** mostra as portas, o tipo de login da
  API e se o vídeo é puro ou por TLS, sem pedir nem enviar senha.
- **Corrige a marca de modo seguro perdida:** editar o gravador, ou exportar
  e importar a lista, apagava o "Usar HTTPS".

## 0.4.0 (2026-12-16)

- **Filtro na lista de câmeras (ao vivo e gravações):** um campo de busca na
  lista lateral filtra por **gravador** (nome ou IP) e por **câmera** (nome);
  ao achar por câmera, abre o gravador e mostra só as que batem. Sem acento e
  sem caixa ("portao" acha "Portão"). Útil com centenas de gravadores.
- **Ajuste de imagem do vídeo:** botão "Imagem" no ao vivo e na reprodução,
  com brilho, contraste, saturação, matiz, **nitidez**, desfoque, sépia,
  preto-e-branco e inverter cores, aplicado a todo o vídeo da tela e lembrado
  entre sessões. A nitidez usa convolução (filtro SVG) e só entra na cadeia
  quando está acima de zero. Não altera o arquivo, só a exibição.
- **Gravadores em modo seguro (API por HTTPS):** firmware novo pode desligar
  a API por HTTP puro e servi-la só por HTTPS (porta 443) — aí o cadastro
  dava "O gravador não tem esse recurso" (um 404). Agora o cadastro
  **detecta sozinho**: se a API HTTP responder 404, tenta por HTTPS na 443 e
  grava o gravador em modo seguro. Há também a caixa **"Usar HTTPS"** no
  formulário e a opção `visor diagnosticar --https`. O certificado próprio
  do aparelho (autoassinado) é aceito. A importação em lote faz o mesmo.
  (Falta o vídeo desses aparelhos: no modo seguro o RTSP puro pode estar
  desligado — a tratar.)

## 0.3.2 (2026-12-15)

- **Corrige "pedido inválido" ao importar listas grandes:** o teto do corpo
  das requisições (64 KiB) cortava a importação de centenas de gravadores
  (ou de um arquivo cifrado, que é maior). Importar passa a aceitar até
  16 MiB.

## 0.3.1 (2026-12-15)

- **Export da lista cifrado:** "Exportar os atuais" agora baixa um arquivo
  **cifrado com uma senha** que você escolhe (PBKDF2-SHA256 + AES-256-GCM,
  a mesma cifra do cofre); importar esse arquivo pede a mesma senha. As
  senhas dos gravadores não ficam mais em texto no arquivo. A lista em
  texto (gerado do seu inventário) continua importável.

## 0.3.0 (2026-12-14)

- **Importar / exportar lista de gravadores** (ADR 0013): botão
  "Importar / exportar" na aba Gravadores. Importa um JSON
  (`nome · IP · usuário · senha`), conferindo cada gravador no aparelho
  (uma tentativa) e cadastrando em lote, com relatório por situação; e
  "Exportar os atuais" baixa o cofre, para levar a outra instalação. A
  lista pode ser gerada do seu inventário; formato em `docs/importar.md`.
- **Tela:** névoa de cor em movimento por trás do vidro e o botão de tema
  numa pílula flutuante no canto.

## 0.2.0 (2026-12-14)

Cliente Linux para gravadores Intelbras (ADR 0007).

- **Windows** (ADR 0012): `visor-windows-amd64.exe`, o mesmo programa.
  Dois cliques (ou um `.dav` arrastado sobre ele) abrem a tela; cofre em
  `%LOCALAPPDATA%\visor\cofre`. Sem instalador e sem assinatura.
- **Ícone** próprio (câmera branca sobre vermelho): favicon da tela e
  ícone do `.exe`, gerado por `scripts/icone` sem ferramenta de fora.

- **Outras marcas pelo ONVIF** (ADR 0011): no cadastro, "Outras marcas
  (ONVIF)". O Visor lê câmeras e endereços de vídeo pelo ONVIF (login
  WS-Security ou Digest do HTTP, uma tentativa só) e libera ao vivo, foto,
  PTZ, relógio e, se o gravador oferecer (Profile G), busca e reprodução
  de gravações, inclusive na aba Gravações. Download do arquivo e
  configuração ainda não. `visor diagnosticar --onvif` testa só o ONVIF.
- **Novo nome: Visor** (antes davlivre; ADR 0010). Comando `visor`; cofre
  e gravações migram sozinhos das pastas antigas na primeira vez.

- **Tela, aba Gravadores:**
  - cofre cifrado com senha mestra (criar, abrir, trancar, trocar a senha)
    (ADR 0006);
  - cadastro conferido no aparelho (uma tentativa só), com aviso de
    relógio fora de hora e de login sem cifra (Basic);
  - ao vivo em mosaico (1/4/9/16, stream extra) e câmera em destaque
    (stream principal), por MSE numa só conexão por aba;
  - PTZ (direções, zoom, foco, velocidade) e foto;
  - gravar trecho ao vivo em MP4 em `~/Vídeos/visor`;
  - busca de gravações no aparelho, assistir direto ou baixar o `.dav`
    para a aba Arquivos;
  - **Buscar na rede**, com o endereço já preenchido no cadastro: varre as
    redes digitadas (CIDR, faixa, curinga `10.*.0.0/24`, inclusive redes
    roteadas; até 65.536 endereços), testando portas 80/554/37777, ONVIF
    direto ao endereço e o realm da API sem login (ADR 0009); ou só a
    rede local pelo ONVIF em multicast.
- **Gravador que não libera a API (CGI):** cadastro "só vídeo", conferido
  por RTSP, com a quantidade de câmeras informada; ao vivo e reprodução por
  período (sem busca, download, PTZ e foto).
- **"Invalid Authority" no cadastro:** modelo opcional; nomes genéricos
  quando os títulos das câmeras são negados.
- **Configurar o gravador** (ADR 0008), um por vez:
  - **Hora:** relógio do gravador × deste computador, "Acertar agora",
    NTP (servidor, porta, intervalo, fuso), horário de verão, caixa da
    configuração recomendada (NTP ligado, fuso 22, sem verão) com "Aplicar
    o recomendado";
  - **Rede:** nome, domínio e, por interface, DHCP, IP, máscara, gateway,
    DNS e MTU; IP novo conferido antes de ir para o cadastro;
  - **Câmeras:** nome e codificação dos streams principal e extra (codec,
    resolução, quadros/s, taxa, GOP, perfil, áudio), com as opções que o
    aparelho informa;
  - **Protocolos:** RTSP e portas RTP, login no ONVIF, SSH, UPnP, DDNS;
  - **Sistema:** nome e número do aparelho, reiniciar;
  - **Avançado:** todas as chaves dos grupos permitidos;
  - sempre: revisão do que muda, cópia anterior em
    `~/.local/share/visor/copias/`, conferência depois, **Desfazer**,
    segunda confirmação para rede e protocolos, senhas nunca expostas.
- **Aba Ao vivo:** mosaico com câmeras de **vários gravadores**, escolhidas
  na lista ao lado (gravador → câmeras, "Todas"); layouts 1, 2×2, 3×3, 4×4
  e **Destaque 1+5**; páginas; lembra a escolha; **Foto do mosaico** salva
  um JPG por câmera em `<pasta das gravações>/fotos/<data-hora>/`.
- **Lista de gravadores:** situação **No ar / Fora do ar** (só uma conexão
  TCP, sem login, a cada 30 s), filtro e busca por nome, IP ou modelo.
- **Cadastro:** **Testar conexão** (portas, ONVIF e realm, sem senha).
- **Visual "liquid glass"** em toda a tela: vidro translúcido com desfoque,
  brilho e fundo colorido; paleta do documento de design; ícones em SVG
  próprio; **switch de tema claro/escuro** (começa pelo do sistema e lembra
  a escolha). Tudo em CSS local, sem fonte, ícone ou script de fora.
- **Gravadores:** cadastrados e achados na rede numa só grade de cartões
  (selo No ar / Fora do ar / Novo), filtros Todos, No ar, Novos na rede e
  Fora do ar, busca; painel ao lado com detalhes, câmeras e ações (Ao vivo,
  Gravações, Configurar, Testar conexão, Editar, Excluir); **cadastro e
  edição num modal** (Esc fecha); "Buscar na rede" abre a varredura no
  próprio cabeçalho.
- **Aba Gravações** (ao lado do Ao vivo): até 4 câmeras de um ou vários
  gravadores, período com atalhos (última hora, hoje, ontem), **linha do
  tempo** por câmera com o que há gravado; clicar numa faixa toca a partir
  daquele ponto; **assistir todas juntas** do mesmo horário; lista de
  trechos com assistir e baixar. Gravador só de vídeo toca o período direto.
- A aba aberta fica no endereço (`#aovivo`, `#gravacoes`): recarregar mantém.
- **Ao vivo:** gravadores **recolhidos** na lista, com expandir para
  escolher as câmeras e a contagem das que estão no mosaico.
- **Aba Arquivos:** baixar o `.dav` original.
- **`abrir`:** `--cofre` e `--gravacoes`.
- **Por baixo:** cliente RTSP (H.264/H.265, Digest/Basic), API HTTP do
  gravador (ADR 0005), gravador fictício para os testes.
- **Ensaio no Chromium (2026-12-14):** gravador fictício (`cmd/dvrfalso`)
  tocando o vídeo real do gravador de teste (H.264 1080p). Passaram:
  - criar o cofre;
  - cadastro com senha errada (recusado, uma tentativa só) e com a certa;
  - mosaico de 4 tocando;
  - destaque, foto e 5 s gravados em MP4;
  - busca, reprodução e download de trecho.

  Nenhuma requisição para fora.
- **Nome dos arquivos gravados:** mantém os acentos ("Lab-fictício", não
  "Lab-fictcio").
- **Falta:**
  - fonte pública de cada endpoint em `docs/api-aparelho.md`;
  - ensaio nos gravadores de teste (um antigo e um novo), inclusive se
    respondem à busca na rede.

## 0.1.0 (não publicada)

Primeira versão.

- **Comandos:**
  - `visor info`: canais, codec, resolução, início e fim, duração, áudio,
    trechos sem gravação e bytes ignorados; com `--json`.
  - `visor converter`: um MP4 por canal (H.264/H.265, AAC dentro). Com
    `--audio`, o G.711/PCM vai para um `.wav` alinhado.
  - `visor abrir`: tela local para abrir, converter, assistir e baixar.
- **O leitor do `.dav` tolera:**
  - o prefixo de 1024 bytes;
  - lixo entre registros;
  - registro sem fecho;
  - arquivo cortado.
- **Buracos na gravação:** viram tempo no MP4. Mudança de resolução gera uma
  parte nova.
- **Enchimento:** `0xFF`/`0x00` no fim do arquivo conta como enchimento, não
  como trecho estragado. A extensão `0x90` entrou na tabela.
- **Progresso:** a barra do `converter` só aparece no terminal.
- **Ensaio:**
  - H.264 real, gerado pelo navegador e embrulhado em `.dav` fictício,
    tocou inteiro no Chromium, com tempos certos;
  - `.dav` real de gravador de laboratório (30 min, 1080p, H.264): o MP4
    tocou e o relógio na imagem bateu com o tempo do vídeo.
- **Falta:** ensaio com H.265, com áudio e com vários canais.
