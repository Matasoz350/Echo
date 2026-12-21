"""Prepare the portable, offline English recognition files at build time."""
from hashlib import sha256
from pathlib import Path
import shutil
import sys
import tempfile
import urllib.request
import zipfile

ENGINE = "https://github.com/ggml-org/whisper.cpp/releases/download/v1.9.2/whisper-bin-x64.zip"
MODEL = "https://huggingface.co/ggerganov/whisper.cpp/resolve/main/ggml-base.en-q5_1.bin"
TARGET = Path(__file__).resolve().parents[1] / "Voice"


def obtain(url, target, digest):
    if not target.is_file():
        with urllib.request.urlopen(url, timeout=100) as src, target.open("wb") as out:
            shutil.copyfileobj(src, out)
    if sha256(target.read_bytes()).hexdigest() != digest:
        raise ValueError(f"Unexpected digest for {target.name}")


def prepare(cache):
    archive = cache / "v1.9.2.zip"
    model = cache / "base.bin"
    obtain(ENGINE, archive, "49dcc16de826f20bd53d44f947a1ae49dfa81f86cad67a64d80820cb192d674a")
    obtain(MODEL, model, "4baf70dd0d7c4247ba2b81fafd9c01005ac77c2f9ef064e00dcf195d0e2fdd2f")
    TARGET.mkdir(exist_ok=True)
    with zipfile.ZipFile(archive) as z:
        for name in z.namelist():
            filename = Path(name).name
            if filename in ("whisper-cli.exe", "whisper.dll") or (
                filename.startswith("ggml") and filename.endswith(".dll")
            ):
                (TARGET / filename).write_bytes(z.read(name))
    shutil.copyfile(model, TARGET / "base.en.bin")


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as work:
        prepare(Path(sys.argv[1]) if len(sys.argv) > 1 else Path(work))
