# 0020 — O autor licencia o código também para um sistema fechado

**Status:** Decidido (2026-12-18)

## Contexto

O Visor é software livre sob GPL-3.0 ([ADR 0002](0002-stack-e-licenca.md)),
público desde a [ADR 0018](0018-abrir-o-codigo.md). Todo o código foi escrito
por um único autor.

O autor também mantém, na empresa onde trabalha, um sistema interno de código
fechado que fala com os mesmos gravadores. Partes do Visor servem lá: ler a
identificação do aparelho, buscar e converter gravações, ler e gravar a
configuração, a varredura e o ONVIF.

Código sob GPL não pode ser copiado para um programa fechado por quem só tem
a licença GPL. Quem escreveu o código pode licenciá-lo de outra forma.

## Decisão

- O autor, como único detentor dos direitos sobre o código do Visor,
  **licencia esse mesmo código também para uso nesse sistema fechado**, fora
  da GPL.
- **O Visor continua GPL-3.0 para todo mundo.** Nada muda para quem usa,
  estuda, modifica ou redistribui o Visor.
- A licença adicional cobre **só o código escrito pelo autor**. Contribuição
  de outra pessoa entra no Visor sob GPL-3.0 e **não** é levada para o
  sistema fechado sem a autorização de quem a escreveu.
- O código é **copiado e adaptado** lá. O Visor não passa a depender do
  sistema fechado, nem o contrário.

## Consequências

- O mesmo código passa a existir em dois lugares. Correção feita num lado não
  chega sozinha ao outro.
- Ao aceitar a primeira contribuição de fora, é preciso separar o que é do
  autor do que não é, para saber o que ainda pode ser copiado.
- A sala limpa ([ADR 0001](0001-sala-limpa-e-escopo.md)) vale para o código onde quer
  que ele esteja: o que foi escrito aqui só de fonte pública continua assim.
- Este repositório segue sem nada que identifique a rede, o parque ou os
  sistemas internos da empresa (ADR 0018).
