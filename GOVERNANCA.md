# Governança do davlivre

Princípios gerais em `../brain/governanca/`. Aqui fica só o que é
específico deste projeto.

## Dados

- **O que o davlivre manipula:** vídeo e áudio de câmeras de segurança. É
  dado sensível: pode mostrar pessoas, placas e rotinas das lojas.
- **Nada sai do computador:** sem telemetria, sem atualização automática e
  sem nenhum endereço externo, nem na tela (CSP só `'self'`).
- **Onde ficam os arquivos:**
  - na linha de comando, os arquivos gerados ficam onde o usuário mandar;
  - na tela, ficam numa pasta temporária que é apagada ao fechar (ADR 0004).
- **No repositório:** nunca entra arquivo `.dav`, `.mp4` ou `.wav` de
  gravação real (o `.gitignore` bloqueia as extensões). Os testes usam só
  arquivos fictícios gerados pelo código (`internal/amostra`).
- **Amostras reais para ensaio:** só de gravador de teste, nunca de loja.
  Ficam fora do repositório (`~/argos-amostras`).

## Rede

Com os gravadores (0.2.0), o davlivre passa a falar com a rede, mas só
com a rede local:
- **gravadores cadastrados:** HTTP e RTSP só com o endereço e as portas do
  cadastro; redirecionamento nunca é seguido;
- **busca na rede:** um `Probe` WS-Discovery em multicast com TTL 1 (não
  passa do roteador), só quando o usuário clica (ADR 0005);
- **senhas:** só no cofre cifrado (ADR 0006); nunca vão para o navegador
  nem para o log;
- **gravador de verdade nos ensaios:** só o de teste, nunca o de loja.

## Segurança da tela

Ver ADR 0004:
- só `127.0.0.1`;
- token de uso único trocado por cookie `HttpOnly`/`SameSite=Strict`;
- conferência de `Host` e `Origin`;
- cabeçalho próprio nos pedidos que mudam algo;
- CSP restrita;
- desligamento por ociosidade.

## Propriedade intelectual

- **Sala limpa (ADR 0001):** nenhum código, binário, documentação fechada,
  nome ou marca de fabricante.
- **O formato:** vem de fonte pública citada em `docs/formato-dav.md`.
- **Licença:** GPL-3.0.
- **Publicação:** publicar fora da empresa é decisão do responsável pelo
  projeto, depois de aprovação interna.

## Build e distribuição

- **Build:** `scripts/build.sh` gera os binários estáticos e o
  `SHA256SUMS`. Só usa o cache local do npm; nada é baixado.
- **Dependências:** Go só com a biblioteca padrão. No front, só React em
  produção.
