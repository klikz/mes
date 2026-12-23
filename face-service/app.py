"""MES yuz servisi: yuzni aniqlash, embeding, sifat tekshiruvi, anti-spoofing va 1:N solishtirish.

Go backend (MES server) ushbu servisga multipart rasm yuboradi va natijani oladi.
Modellar:
  - InsightFace buffalo_l: yuz aniqlash (det_10g) + embeding (w600k_r50, 512 o'lchamli).
  - MiniFASNetV2 (opsional): anti-spoofing — bosma surat/ekran replikasi aniqlash.
"""

import json
import math
import os
import sys

import cv2
import numpy as np
import onnxruntime as ort
from fastapi import FastAPI, File, Form, HTTPException, UploadFile
from insightface.app import FaceAnalysis

BASE_DIR = os.path.dirname(os.path.abspath(__file__))
HOST = os.getenv("FACE_HOST", "127.0.0.1")
PORT = int(os.getenv("FACE_PORT", "8090"))
SPOOF_MODEL_PATH = os.getenv("SPOOF_MODEL_PATH", os.path.join(BASE_DIR, "models", "minifasnet_v2.onnx"))
SPOOF_THRESHOLD = float(os.getenv("SPOOF_THRESHOLD", "0.85"))  # liveness score >= threshold => haqiqiy yuz
MAX_UPLOAD_MB = int(os.getenv("FACE_MAX_UPLOAD_MB", "10"))

# Sifat tekshiruvi chegaralari
MIN_DET_SCORE = float(os.getenv("FACE_MIN_DET_SCORE", "0.60"))   # aniqlash ishonchi
MIN_FACE_RATIO = 0.04                                            # yuz maydoni / rasm maydoni (min)
MAX_FACE_RATIO = 0.85                                            # yuz maydoni / rasm maydoni (max)
MIN_BLUR = float(os.getenv("FACE_MIN_BLUR", "45.0"))             # Laplacian dispersiyasi (min)
MIN_BRIGHTNESS = 40.0                                            # o'rtacha yorqinlik (min)
MAX_BRIGHTNESS = 225.0                                           # o'rtacha yorqinlik (max)
MAX_HEAD_ANGLE = float(os.getenv("FACE_MAX_HEAD_ANGLE", "32.0")) # gradus: yaw/pitch/roll

app = FastAPI(title="MES face service", docs_url=None, redoc_url=None)

face_app: FaceAnalysis | None = None
spoof_session: ort.InferenceSession | None = None


@app.on_event("startup")
def load_models() -> None:
    global face_app, spoof_session
    face_app = FaceAnalysis(name="buffalo_l", providers=["CPUExecutionProvider"])
    face_app.prepare(ctx_id=0, det_size=(640, 640))
    if os.path.exists(SPOOF_MODEL_PATH):
        spoof_session = ort.InferenceSession(SPOOF_MODEL_PATH, providers=["CPUExecutionProvider"])
    else:
        print(f"OGOHLANTIRISH: anti-spoofing modeli topilmadi ({SPOOF_MODEL_PATH}); "
              "spoof tekshiruvi o'tkazib yuboriladi. install.sh ni qarang.", file=sys.stderr)


def decode_image(data: bytes) -> np.ndarray:
    img = cv2.imdecode(np.frombuffer(data, np.uint8), cv2.IMREAD_COLOR)
    if img is None:
        raise HTTPException(status_code=400, detail="rasm formati noto'g'ri (JPEG/PNG kerak)")
    return img


def estimate_angles(kps: np.ndarray) -> tuple[float, float, float]:
    """5 ta kalit nuqtadan (ko'zlar, burun, og'iz burchaklari) bosh burchaklarini taxminan hisoblaydi.

    Qaytaradi: (yaw, pitch, roll) gradusda. Gate maqsadida (keskin burchakni rad etish) yetarli.
    """
    re_, le_, nose, rmo, lmo = kps  # insightface tartibi: o'ng ko'z, chap ko'z, burun, og'iz o'ng, og'iz chap
    eye_dist = float(np.linalg.norm(re_ - le_))
    if eye_dist < 1e-6:
        return 0.0, 0.0, 0.0
    mid = (re_ + le_) / 2.0

    # roll: ko'zlar chizig'ining burchagi
    roll = math.degrees(math.atan2(float(le_[1] - re_[1]), float(le_[0] - re_[0])))
    if roll > 90:
        roll -= 180
    if roll < -90:
        roll += 180

    # yaw: burun ko'zlar o'rtasidan qanchalik chetga chiqqan
    yaw_off = float(nose[0] - mid[0]) / eye_dist
    yaw = math.degrees(math.asin(max(-1.0, min(1.0, yaw_off * 2.2))))

    # pitch: burun-og'iz masofasining ko'z-burunga nisbati (pastga egilganda nisbat kichrayadi)
    nose_eye = float(np.linalg.norm(nose - mid))
    nose_mouth = float(np.linalg.norm((rmo + lmo) / 2.0 - nose))
    ratio = nose_mouth / max(nose_eye, 1e-6)
    pitch = math.degrees(math.atan2(1.05 - ratio, 1.6)) * 1.8  # ~0 tengorazm holatda ~0
    return yaw, pitch, roll


def quality_check(img: np.ndarray, face) -> dict:
    """Yuz sifatini tekshiradi: bitta yuz, aniqlik, o'lcham, xiraloq, yorug'lik, burchak."""
    h, w = img.shape[:2]
    reasons: list[str] = []
    x1, y1, x2, y2 = [int(v) for v in face.bbox]
    x1, y1 = max(0, x1), max(0, y1)
    x2, y2 = min(w, x2), min(h, y2)
    crop = img[y1:y2, x1:x2]

    face_ratio = float((x2 - x1) * (y2 - y1)) / float(w * h) if w and h else 0.0
    gray = cv2.cvtColor(crop, cv2.COLOR_BGR2GRAY) if crop.size else np.zeros((8, 8), np.uint8)
    gray_small = cv2.resize(gray, (200, 200)) if gray.size else gray
    blur = float(cv2.Laplacian(gray_small, cv2.CV_64F).var())
    brightness = float(gray.mean()) if gray.size else 0.0
    yaw, pitch, roll = estimate_angles(face.kps)

    if face_ratio < MIN_FACE_RATIO:
        reasons.append("yuz rasmda juda kichik — yaqinroq turing")
    if face_ratio > MAX_FACE_RATIO:
        reasons.append("yuz rasmni to'liq egallab olgan — orqaga cheking")
    if blur < MIN_BLUR:
        reasons.append("rasm xira — kamerani toza suring yoki qo'lni tebranishdan saqlang")
    if brightness < MIN_BRIGHTNESS:
        reasons.append("juda qorong'i — yorug'liroq joyga o'ting")
    if brightness > MAX_BRIGHTNESS:
        reasons.append("juda yorqin — yorug'lik to'g'ridan-to'g'ri tushmasligi kerak")
    if abs(yaw) > MAX_HEAD_ANGLE or abs(pitch) > MAX_HEAD_ANGLE or abs(roll) > MAX_HEAD_ANGLE:
        reasons.append("yuz to'g'ridan-to'g'ri ko'rinmayapti — boshni tekislating")

    return {
        "detected": True,
        "pass": len(reasons) == 0,
        "reasons": reasons,
        "faces": 1,
        "score": float(face.det_score),
        "blur": round(blur, 1),
        "brightness": round(brightness, 1),
        "face_ratio": round(face_ratio, 3),
        "yaw": round(yaw, 1),
        "pitch": round(pitch, 1),
        "roll": round(roll, 1),
    }


def anti_spoof(img: np.ndarray, face) -> dict:
    """MiniFASNetV2: 2.7x margin bilan kesilgan yuz maydoni, 80x80, BGR, [0,1]."""
    if spoof_session is None:
        return {"checked": False, "real": True, "score": 1.0}
    x1, y1, x2, y2 = face.bbox
    h, w = img.shape[:2]
    cx, cy = (x1 + x2) / 2.0, (y1 + y2) / 2.0
    side = max(x2 - x1, y2 - y1) * 2.7
    hx, hy = side / 2.0, side / 2.0
    # kesish maydonini rasm ichida saqlash (cheklarida to'ldirish)
    x1c, x2c = int(max(0, cx - hx)), int(min(w, cx + hx))
    y1c, y2c = int(max(0, cy - hy)), int(min(h, cy + hy))
    crop = img[y1c:y2c, x1c:x2c]
    if crop.size == 0:
        return {"checked": False, "real": True, "score": 1.0}
    crop = cv2.resize(crop, (80, 80), interpolation=cv2.INTER_AREA)
    blob = crop.astype(np.float32) / 255.0
    blob = blob.transpose(2, 0, 1)[None, ...]  # NCHW
    inp_name = spoof_session.get_inputs()[0].name
    out = spoof_session.run(None, {inp_name: blob})[0][0]
    # softmax
    e = np.exp(out - out.max())
    probs = e / e.sum()
    live = float(probs[0])  # [live, print-attack, replay-attack]
    return {"checked": True, "real": live >= SPOOF_THRESHOLD, "score": round(live, 4)}


def cosine_match(embedding: np.ndarray, candidates: list[dict]) -> dict | None:
    best_id, best_score = None, -1.0
    for cand in candidates:
        try:
            ref = np.asarray(cand["embedding"], dtype=np.float32)
        except (KeyError, TypeError, ValueError):
            continue
        if ref.shape != embedding.shape:
            continue
        ref = ref / (np.linalg.norm(ref) + 1e-12)
        score = float(np.dot(embedding, ref))
        if score > best_score:
            best_id, best_score = str(cand.get("id", "")), score
    if best_id is None:
        return None
    return {"id": best_id, "score": round(best_score, 4)}


@app.get("/health")
def health() -> dict:
    return {
        "ok": face_app is not None,
        "recognition": face_app is not None,
        "anti_spoof": spoof_session is not None,
    }


@app.post("/analyze")
async def analyze(file: UploadFile = File(...), candidates: str = Form(""), mode: str = Form("verify")) -> dict:
    if face_app is None:
        raise HTTPException(status_code=503, detail="modellar hali yuklanmagan")
    data = await file.read()
    if len(data) > MAX_UPLOAD_MB * 1024 * 1024:
        raise HTTPException(status_code=400, detail="rasm juda katta")
    img = decode_image(data)

    faces = face_app.get(img)
    result: dict = {
        "ok": True,
        "quality": {"detected": False, "pass": False, "reasons": [], "faces": len(faces)},
        "spoof": {"checked": False, "real": True, "score": 1.0},
        "embedding": None,
        "match": None,
    }
    if len(faces) == 0:
        result["quality"]["reasons"] = ["yuz topilmadi — kameraga qarab turing"]
        return result
    if len(faces) > 1:
        result["quality"]["reasons"] = ["bir nechta yuz ko'rindi — faqat bitta kishi bo'lsin"]
        return result

    face = max(faces, key=lambda f: f.det_score)
    if face.det_score < MIN_DET_SCORE:
        result["quality"]["reasons"] = ["yuz ishonchsiz aniqlandi — yorug'lik va masofani tekshiring"]
        return result

    quality = quality_check(img, face)
    result["quality"] = quality
    if not quality["pass"]:
        return result

    spoof = anti_spoof(img, face)
    result["spoof"] = spoof
    # Ro'yxatdan o'tkazishda (mode=enroll) anti-spoofing talab qilinmaydi:
    # admin kiritadigan etalon rasm oddiy fotosurat bo'lishi mumkin.
    # Kirish/qabul qilishda (mode=verify) jonlilik majburiy.
    if not spoof["real"] and mode != "enroll":
        result["quality"]["pass"] = False
        result["quality"]["reasons"] = ["surat haqiqiy emas (bosma/screen aniqlandi)"]
        return result

    embedding = np.asarray(face.normed_embedding, dtype=np.float32)
    embedding = embedding / (np.linalg.norm(embedding) + 1e-12)
    result["embedding"] = [round(float(v), 6) for v in embedding]

    if candidates.strip():
        try:
            cand_list = json.loads(candidates)
        except json.JSONDecodeError:
            cand_list = []
        if isinstance(cand_list, list) and cand_list:
            result["match"] = cosine_match(embedding, cand_list)
    return result


if __name__ == "__main__":
    import uvicorn

    uvicorn.run(app, host=HOST, port=PORT)