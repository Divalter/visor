# Visor

Cliente livre (GPL-3.0) para Linux de gravadores Intelbras (ao vivo,
busca, download, PTZ) e leitor/conversor de vídeos `.dav` (ADR 0007). Resumo:
`../brain/projetos/visor.md`.

## Restrições que não se negociam

- Sala limpa (ADR 0001/0007): nada do programa ou do SDK do fabricante, nem
  desmontagem nem tráfego capturado dele. Fontes: RFCs, documentação
  pública, leitores livres e ensaio no gravador de teste. O nome do
  fabricante só para dizer compatibilidade; nunca nome, logo ou aparência
  do programa dele. Fatos novos vão para `docs/formato-dav.md` ou
  `docs/api-aparelho.md` com a fonte.
- Uso interno da equipe (ADR 0013). Única exceção à sala limpa: o arquivo
  de exportação do SIM Play (`*.isx.zip`), para importar gravadores; fatos
  em `docs/simplay-export.md`. Senhas que vierem dele nunca aparecem em
  tela, log, saída de comando ou teste; arquivo real nunca no repo.
- Nunca versionar gravação real (`.dav`, `.mp4`, `.wav`). Testes só com
  `internal/amostra`. Amostra real só de gravador de teste, fora do repo.
- Nada externo em runtime nem no build (brain 0006): Go só stdlib; npm só
  com `--offline`.
- Português em todo texto visível.
- Decisão nova → `docs/decisoes/NNNN-*.md` + linha no README de lá.

## Comandos

- `go test ./...` e `go vet ./...`
- `cd web && npx tsc -b && npx oxlint src && npx vitest run`
- `scripts/build.sh [versão]` → `bin/` (recompila a tela em `internal/tela/dist`)
- Commits: `tipo(escopo): descrição` em português.
