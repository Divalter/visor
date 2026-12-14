# 0006 — Cofre cifrado para os gravadores cadastrados

**Status:** Decidido (2026-12-14)

## Contexto

Para ver as câmeras sem digitar tudo de novo a cada vez, o davlivre
precisa guardar endereço, usuário e senha de cada gravador. Senha de
gravador dá acesso a câmeras de segurança: não pode ficar em texto puro
no disco.

## Decisão

- **Local:** `$XDG_DATA_HOME/davlivre/cofre` (padrão
  `~/.local/share/davlivre/cofre`), permissão `0600`.
- **Cifra:** AES-256-GCM, com chave derivada de uma **senha mestra** por
  PBKDF2-SHA256 (600 000 iterações, sal aleatório de 16 bytes).
  - **Senha mestra:** no mínimo 10 caracteres. Não é guardada em lugar
    nenhum; perdê-la é perder o cofre (os gravadores são cadastrados de novo).
- **Arquivo:** marca + versão, iterações, sal e nonce em claro; o
  cabeçalho inteiro entra como dado associado do GCM, então qualquer byte
  alterado faz a abertura falhar.
- **Gravação:** em arquivo temporário e troca atômica, guardando a cópia
  anterior (`cofre.anterior`) para não perder tudo numa queda no meio.
- **Só Go padrão:** `crypto/pbkdf2`, `crypto/aes`, `crypto/cipher`. Nada de
  chaveiro do sistema por enquanto, para não depender de serviço de fora.

## Consequências

- O cofre só abre com a senha mestra, a cada vez que a tela sobe.
- Integração com o chaveiro do sistema (Secret Service) pode vir depois,
  numa decisão própria.
