# 0013 — Uso interno e importação da lista do SIM Play

**Status:** Decidido (2026-12-14) · revisto pela [0018](0018-abrir-o-codigo.md) (2026-12-17)

> **Revisto pela [ADR 0018](0018-abrir-o-codigo.md):** o Visor volta a ser
> software livre público. A importação acabou sendo por **JSON genérico**
> (ver [`docs/importar.md`](../importar.md)); o arquivo do SIM Play não
> chegou a ser estudado, então não houve exceção à sala limpa em uso e não
> há nada a remover do código. O texto abaixo fica como registro histórico.

## Contexto

Para a equipe trocar de programa, os gravadores já cadastrados (cerca de
200) precisam vir junto. Cadastrar um a um não é viável. O SIM Play
exporta a lista num arquivo próprio (`*.isx.zip`), cujo formato não é
documentado em público. A sala limpa (ADR 0001/0007) não permitia
estudá-lo.

## Decisão

- O Visor passa a ser **de uso interno da equipe**: não é publicado nem
  distribuído para fora. O ADR 0010 (nome) e o ADR 0012 (Windows)
  continuam valendo.
- **Exceção única à sala limpa:** é permitido estudar o **arquivo
  exportado pelo SIM Play**, que são dados da própria equipe, para
  importar os gravadores. Continuam proibidos o instalador, o programa,
  o SDK, a desmontagem e o tráfego capturado.
- O que for descoberto vai para `docs/simplay-export.md`, com a fonte
  (ensaio com o arquivo de exportação da equipe e especificação pública
  do ZIP, APPNOTE da PKWARE).
- As senhas dos gravadores que vierem do arquivo vão direto para o cofre
  cifrado (ADR 0006). Nunca aparecem em tela, log, relatório nem teste.
  A senha da exportação é digitada na tela ou no terminal, nunca guardada.
- Nenhum arquivo de exportação real entra no repositório. Os testes usam
  um arquivo fictício gerado pelo próprio teste.

## Consequências

- O Visor deixa de poder ser publicado como software livre sem rever
  esta decisão (seria preciso tirar o importador).
- Uma versão nova do SIM Play pode mudar o formato; o importador avisa
  quando não reconhecer o arquivo.
