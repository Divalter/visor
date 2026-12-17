# 0018 — Abrir o código: software livre no GitHub público

**Status:** Decidido (2026-12-17)

## Contexto

A [ADR 0013](0013-uso-interno-e-importar-simplay.md) deixou o Visor **de uso
interno da equipe**, por causa de uma exceção à sala limpa que se pensou em
abrir: estudar o arquivo exportado pelo SIM Play (`*.isx.zip`) para importar
os gravadores em lote.

Na prática isso **não aconteceu**. A exportação do SIM Play é um ZIP cifrado
cuja senha depende de um segredo embutido no programa, que a sala limpa não
deixa recuperar (ver [`docs/importar.md`](../importar.md)). A importação em
lote acabou sendo feita por um **arquivo JSON genérico**, gerado do próprio
inventário da equipe — nada do fabricante, nada de formato fechado. O
`docs/simplay-export.md` previsto na 0013 nunca foi criado.

Ou seja: **não há, no código nem na documentação, nenhum material que a sala
limpa (ADR 0001/0007) proíba.** O que levou a 0013 a fechar o projeto não se
concretizou.

## Decisão

- O Visor passa a ser **software livre público**, publicado no **GitHub sob
  GPL-3.0** (a licença já adotada na [ADR 0002](0002-stack-e-licenca.md)).
- A cláusula de **uso interno** da [ADR 0013](0013-uso-interno-e-importar-simplay.md)
  fica **revista**: cai o uso interno; o importador por JSON genérico
  continua, sem nada a remover.
- O repositório público **não leva** nada que identifique a rede ou o parque
  da empresa: IPs reais, séries, nomes de câmera, nomes de loja, esquema de
  banco ou sistemas internos saem dos exemplos e das notas de ensaio (passam
  a placeholders). Gravações reais e o cofre nunca foram versionados e
  continuam fora (`.gitignore`).
- A sala limpa segue valendo igual: fatos da API e do formato só de fonte
  pública, RFC, leitor livre ou ensaio no gravador de teste, com a fonte
  citada; o nome do fabricante só para dizer compatibilidade.

## Consequências

- Qualquer pessoa pode usar, estudar e contribuir; some a restrição de
  distribuição.
- As notas de ensaio em [`docs/api-aparelho.md`](../api-aparelho.md) perdem os
  IPs e identificadores reais, mas **mantêm os fatos técnicos** (modelos,
  firmwares, comportamento da API) — que é o que interessa.
- Credenciais de gravador continuam só no cofre cifrado (ADR 0006), nunca em
  tela, log, saída de comando nem teste.
