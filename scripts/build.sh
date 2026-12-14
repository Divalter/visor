#!/usr/bin/env bash
# Compila a tela (web/) para dentro do binário e gera os executáveis
# estáticos de Linux em bin/. Uso: scripts/build.sh [versão]
set -euo pipefail

raiz="$(cd "$(dirname "$0")/.." && pwd)"
versao="${1:-$(git -C "$raiz" describe --tags --always --dirty 2>/dev/null || echo dev)}"

cd "$raiz/web"
if [ ! -d node_modules ]; then
	# Só do cache local: o build não busca nada na internet.
	npm ci --offline --no-audit --no-fund
fi
npm run build

cd "$raiz"
mkdir -p bin
for arq in amd64 arm64; do
	CGO_ENABLED=0 GOOS=linux GOARCH="$arq" go build -trimpath \
		-ldflags "-s -w -X main.versao=$versao" \
		-o "bin/visor-linux-$arq" ./cmd/visor
done
(cd bin && sha256sum visor-linux-* > SHA256SUMS)
echo "Pronto: bin/visor-linux-amd64 e bin/visor-linux-arm64 ($versao)"
