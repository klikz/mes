#!/usr/bin/env bash
# MES yuz servisini o'rnatish (Ubuntu). Python 3.10-3.12 tavsiya etiladi.
# Ishlatish: bash install.sh
set -euo pipefail
cd "$(dirname "$0")"

PY="${PYTHON:-python3}"
echo "1) Python versiyasi: $($PY --version 2>&1)"
$PY - <<'EOF'
import sys
if sys.version_info < (3, 9):
    sys.exit("Python 3.9+ kerak")
if sys.version_info >= (3, 13):
    print("OGOHLANTIRISH: Python 3.13+ da onnxruntime wheel'i bo'lmasligi mumkin.")
    print("Tavsiya: sudo apt install python3.12 python3.12-venv va PYTHON=python3.12 bash install.sh")
EOF

echo "2) Virtual muhit (.venv)"
$PY -m venv .venv
# shellcheck disable=SC1091
source .venv/bin/activate
pip install --upgrade pip wheel >/dev/null
echo "3) Paketlar o'rnatilmoqda (bir necha daqiqa davom etishi mumkin)"
pip install -r requirements.txt

echo "4) Anti-spoofing modeli (MiniFASNetV2, ~1.7 MB)"
mkdir -p models
if [ ! -f models/minifasnet_v2.onnx ]; then
  curl -fL --retry 3 -o models/minifasnet_v2.onnx \
    "https://huggingface.co/garciafido/minifasnet-v2-anti-spoofing-onnx/resolve/main/minifasnet_v2.onnx"
else
  echo "   allaqachon mavjud, o'tkazib yuborildi"
fi

echo "5) InsightFace buffalo_l modeli (~300 MB, birinchi marta yuklanadi)"
python - <<'EOF'
from insightface.app import FaceAnalysis
app = FaceAnalysis(name="buffalo_l", providers=["CPUExecutionProvider"])
app.prepare(ctx_id=0, det_size=(640, 640))
print("   buffalo_l tayyor (~/.insightface/models/buffalo_l)")
EOF

echo
echo "Tayyor. Ishga tushirish:"
echo "  .venv/bin/uvicorn app:app --host 127.0.0.1 --port 8090"
echo
echo "Yoki systemd servisi (root sifatida):"
echo "  cp mes-face.service /etc/systemd/system/"
echo "  systemctl daemon-reload && systemctl enable --now mes-face"