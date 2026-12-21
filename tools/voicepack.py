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


def prepare_speakers(cache):
    import tarfile
    root = "https://github.com/k2-fsa/sherpa-onnx/releases/download/"
    packages = [
        ("v1.13.2/sherpa-onnx-v1.13.2-win-x64-shared-MD-Release.tar.bz2",
         "f91f488186e797dd9e9bc2a3dcbe18ddd244627af5d9fa3707f7a2f3bc4032ce"),
        ("tts-models/kokoro-int8-en-v0_19.tar.bz2",
         "c9f0dd393615805b0bab050c340834d5e684e732aec91c0e860cd30e982c08bd")
    ]
    folder = TARGET / "Speakers"
    folder.mkdir(parents=True, exist_ok=True)
    for path, digest in packages:
        archive = cache / path.split("/")[-1]
        obtain(root + path, archive, digest)
        with tarfile.open(archive, "r|bz2") as tar:
            for member in tar:
                if not member.isfile():
                    continue
                parts = member.name.split("/")[1:]
                if not parts or ".." in parts:
                    continue
                name = "/".join(parts)
                if name in ("lib/onnxruntime.dll", "lib/sherpa-onnx-c-api.dll",
                            "lib/onnxruntime_providers_shared.dll"):
                    name = parts[-1]
                elif name not in ("model.int8.onnx", "tokens.txt", "voices.bin", "LICENSE") and not name.startswith("espeak-ng-data/"):
                    continue
                target = folder / name
                target.parent.mkdir(parents=True, exist_ok=True)
                with tar.extractfile(member) as source, target.open("wb") as out:
                    shutil.copyfileobj(source, out)


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as work:
        prepare_speakers(Path(sys.argv[1]) if len(sys.argv) > 1 else Path(work))
