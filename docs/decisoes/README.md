# Decisões (ADRs)

Cada decisão de arquitetura, escopo ou segurança vira um arquivo numerado,
com o contexto e o porquê. Próximo número = maior existente + 1.

| # | Decisão |
|---|---|
| [0001](0001-sala-limpa-e-escopo.md) | Sala limpa (nada de fabricante) e escopo da primeira versão (revista em parte pela 0007) |
| [0002](0002-stack-e-licenca.md) | Go só com a biblioteca padrão, tela React embutida, GPL-3.0 |
| [0003](0003-audio.md) | Áudio: AAC no MP4, G.711/PCM num WAV à parte |
| [0004](0004-tela-local.md) | Tela local só em 127.0.0.1, token de uso único, pasta temporária apagada ao sair |
| [0005](0005-api-publica-dos-aparelhos.md) | Falar com o gravador só por RTSP e pela API HTTP pública |
| [0006](0006-cofre-de-gravadores.md) | Cofre cifrado (AES-GCM + senha mestra) para os gravadores cadastrados |
| [0007](0007-cliente-linux-para-gravadores.md) | Escopo: cliente Linux para gravadores Intelbras; sala limpa mantida, nome do fabricante só para compatibilidade |
| [0008](0008-configurar-o-gravador.md) | Configurar um gravador por vez: grupos permitidos, cópia, revisão, conferência e confirmação para o que é arriscado |
| [0009](0009-varredura-de-redes.md) | Varrer as redes digitadas (inclusive roteadas): portas, ONVIF unicast e realm HTTP, sem login; até 65.536 endereços |
| [0010](0010-nome-visor.md) | O projeto passa a se chamar Visor; pastas antigas migram sozinhas, marca do cofre mantida |
| [0011](0011-outras-marcas-pelo-onvif.md) | Outras marcas pelo ONVIF (ao vivo, foto, PTZ, relógio, busca e reprodução de gravações); Intelbras continua pela API HTTP |
| [0012](0012-executavel-windows.md) | Executável para Windows (mesmo código, sem instalador nem assinatura) e ícone próprio gerado sem ferramenta de fora |
| [0013](0013-uso-interno-e-importar-simplay.md) | Importar a lista de gravadores por JSON (revista pela 0018: o Visor volta a ser software livre público) |
| [0014](0014-janela-de-aplicativo.md) | Abre como aplicativo em janela própria (Chromium instalado em modo app, sem dependência nova); fechar a janela encerra o Visor e vice-versa |
| [0015](0015-sobreposicao-no-gravador.md) | Sobreposição (OSD) gravada no próprio gravador (grupo `VideoWidget`): nome, data/hora e marca d'água, por cantos; painel flutuante sobre a câmera ao vivo |
| [0016](0016-informacoes-do-aparelho.md) | Aba "Informações" no cadastro: identificação lida do aparelho (modelo, firmware, série, MAC, codificação por canal), guardada no cofre e relida a cada abertura |
| [0017](0017-configurar-a-camera.md) | Configurar a câmera pelo gravador: detecção de movimento (sensibilidade, ações, agenda, área 22×18), imagem (`VideoColor`) e alertas (`LossDetect`/`BlindDetect`); só o que mudou, sem senha |
| [0018](0018-abrir-o-codigo.md) | Abrir o código no GitHub público sob GPL-3.0: revê o uso interno da 0013; importador por JSON genérico, nada de sala limpa a remover |
| [0019](0019-alertas-gravados.md) | Aba "Alertas": gravações disparadas por alarme (movimento, obstrução, perda…) pelo mesmo mediaFileFind com Flags=Event; só Intelbras |
| [0020](0020-licenca-tambem-para-uso-fechado.md) | O autor licencia o código também para um sistema fechado onde trabalha; o Visor continua GPL-3.0; só código do autor, contribuição de fora não é levada sem autorização |
| [0021](0021-tecnologias-da-camera.md) | Ícones de tecnologias por câmera (PTZ, áudio, movimento, PoE, codec, resolução) onde a câmera aparece, do que a identificação já lê; infravermelho e PTZ por CGI ficam para ensaio |
| [0022](0022-cli-de-automacao.md) | CLI de automação dos gravadores (descobrir, identificar, gravações, alertas, baixar, foto, PTZ, config, hora, reiniciar), com `--json`; senha nunca em opção (VISOR_SENHA / VISOR_COFRE_SENHA) |
| [0023](0023-resetar-o-cofre.md) | Resetar o cofre quando a senha-mestra é perdida (apaga os cadastros, confirma com "APAGAR"); tela "Esqueci a senha" e `visor cofre resetar`; não revela nada e desencalha o app |
| [0024](0024-modo-demonstracao.md) | Modo demonstração (`visor abrir --demo`): 3 gravadores fictícios (`internal/falso`) com cenas desenhadas por código em H.264 de verdade (`internal/cena`) e um cofre temporário já aberto, para capturas de tela sem expor nada real; as telas do README saem dele |
