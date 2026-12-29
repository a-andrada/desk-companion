"""The character's own voice: Chatterbox Turbo, on the processor.

Without voice/reference.wav it uses the voice that comes with the model. An adapter
(LoRA) in voice/adapter/ is used as well if there is one. See docs/voice.md.

Ways to run it:
  speak.py            answers the app: one line in ("output file<TAB>text" as base64),
                      one line out (READY, then OK or FAIL for each request)
  speak.py --lines    makes all the fixed lines of voice-lines/lines.json
  speak.py --new      makes only those that have no sound file yet
"""
import base64
import json
import os
import re
import sys
from pathlib import Path

os.environ["CUDA_VISIBLE_DEVICES"] = ""  # leave the graphics card alone
os.environ["HF_HUB_OFFLINE"] = "1"  # never go online

HOME = Path(__file__).resolve().parent.parent
REFERENCE = HOME / "voice" / "reference.wav"
ADAPTER = HOME / "voice" / "adapter"
MODEL = HOME / "voice" / "model"

answers = sys.stdout
sys.stdout = sys.stderr  # the libraries print a lot; keep the answers clean


def load():
    import torch
    from chatterbox.tts_turbo import ChatterboxTurboTTS

    torch.set_num_threads(max(1, (os.cpu_count() or 4) // 2))
    speaker = ChatterboxTurboTTS.from_local(MODEL, "cpu")

    if (ADAPTER / "adapter.safetensors").exists():
        add_adapter(speaker)
    if REFERENCE.exists():
        speaker.prepare_conditionals(str(REFERENCE))
    return speaker


def add_adapter(speaker):
    import torch
    from safetensors.torch import load_file

    # The adapter is a set of small low-rank changes to the base weights.
    options = json.loads((ADAPTER / "adapter.json").read_text("utf-8"))["adapter"]
    strength = options["alpha"] / options["rank"]
    parts = load_file(ADAPTER / "adapter.safetensors")
    weights = dict(speaker.t3.named_parameters())
    names = {key.rsplit(".lora_", 1)[0] for key in parts}
    with torch.no_grad():
        for name in names:
            change = strength * parts[name + ".lora_B"] @ parts[name + ".lora_A"]
            weight = weights[name + ".weight"]
            if name.startswith("tfmr."):  # GPT-2 layers store their weights turned
                change = change.T
            if change.shape != weight.shape:
                raise ValueError(f"adapter does not fit at {name}")
            weight += change.to(weight.dtype)


def say(speaker, text, file):
    import soundfile
    import torch

    pieces = []
    for sentence in split(text):
        with torch.inference_mode():
            pieces += [speaker.generate(sentence).squeeze(0), torch.zeros(speaker.sr // 6)]
    sound = torch.cat(pieces)
    # The model speaks softly and unevenly: bring everything to the same loudest point.
    sound *= min(0.7 / max(float(sound.abs().max()), 1e-4), 6.0)
    soundfile.write(str(file), sound.numpy(), speaker.sr, subtype="PCM_16")


def split(text, limit=220):
    """Whole sentences, joined up to a length the model handles well."""
    parts = []
    for sentence in re.split(r"(?<=[.!?])\s+", text.strip()):
        if parts and len(parts[-1]) + len(sentence) < limit:
            parts[-1] += " " + sentence
        else:
            parts.append(sentence)
    return parts


def make_lines(speaker, only_new):
    sets = json.loads((HOME / "voice-lines" / "lines.json").read_text("utf-8"))
    for name, entry in sets.items():
        folder = HOME / "voice-lines" / name
        folder.mkdir(exist_ok=True)
        for number, line in enumerate(entry["lines"], 1):
            file = folder / f"{number:02}.wav"
            if only_new and file.exists():
                continue
            say(speaker, line, file)
            print(name, number, line, file=answers, flush=True)


def answer(speaker):
    print("READY", file=answers, flush=True)
    for request in sys.stdin:
        try:
            file, text = base64.b64decode(request).decode("utf-8").split("\t", 1)
            say(speaker, text, file)
            print("OK", file=answers, flush=True)
        except Exception as error:
            print(error, file=sys.stderr)
            print("FAIL", file=answers, flush=True)


if __name__ == "__main__":
    voice = load()
    if "--lines" in sys.argv or "--new" in sys.argv:
        make_lines(voice, "--new" in sys.argv)
    else:
        answer(voice)
