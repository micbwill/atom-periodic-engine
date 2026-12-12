#!/usr/bin/env bash
set -euo pipefail

mkdir -p media_out
echo "=== 1. Capturing Clean Terminal Showcase (make flex -> media_out/flex_showcase.txt) ==="
if grep -q "^flex:" Makefile; then
  make --no-print-directory flex | tee media_out/flex_showcase.txt
else
  make --no-print-directory bencharena | tee media_out/flex_showcase.txt
fi

echo "=== 2. Starting Epistemic Sovereign Cloud Server (:8090) for Visual Capture ==="
CGO_ENABLED=1 go run -ldflags="-s -w" ./cmd/saas > /tmp/epistemic_saas.log 2>&1 &
SAAS_PID=$!
trap "kill $SAAS_PID 2>/dev/null || true" EXIT
sleep 2

BROWSER=""
for bin in google-chrome chromium chromium-browser; do
  if command -v "$bin" >/dev/null 2>&1; then
    BROWSER="$bin"
    break
  fi
done

if [ -n "$BROWSER" ]; then
  echo "=== 3. Snapping 1920x1080 High-Contrast Screenshots via $BROWSER ==="
  "$BROWSER" --headless --disable-gpu --window-size=1920,1080 --virtual-time-budget=3000 \
    --screenshot=media_out/01_molecule_longhouse_lab.png "http://localhost:8090/lab?autoplay=1" 2>/dev/null || true
  "$BROWSER" --headless --disable-gpu --window-size=1920,1080 --virtual-time-budget=2000 \
    --screenshot=media_out/02_sovereign_saas_console.png "http://localhost:8090/saas_console.html" 2>/dev/null || true
else
  echo "[INFO] No headless Chrome/Chromium detected; open http://localhost:8090/lab?autoplay=1 in your browser."
fi

echo "=== MEDIA CAPTURE COMPLETE ==="
ls -lh media_out/
