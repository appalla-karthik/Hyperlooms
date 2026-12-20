"""Private Intel UHD 620 trial. Accept only the dashboard's four training pairs."""

import json
import math
import re
import sys
import warnings
from importlib.metadata import version

SAMPLE = {"schemaVersion": 1, "features": [[1], [2], [3], [4]],
          "targets": [2, 4, 6, 8], "epochs": 20, "learningRate": 0.01}


def unique(pairs):
    obj = dict(pairs)
    if len(obj) != len(pairs):
        raise ValueError("duplicate input field")
    return obj


def parse_request(raw):
    if not 0 < len(raw) <= 32768:
        raise ValueError("invalid sample size")
    request = json.loads(raw.decode("utf-8"), object_pairs_hook=unique)
    if json.dumps(request, sort_keys=True) != json.dumps(SAMPLE, sort_keys=True):
        raise ValueError("only the fixed UHD 620 dashboard sample is allowed")
    return request


def select_adapter(dml):
    count = dml.device_count()
    if not 1 <= count <= 16:
        raise RuntimeError("invalid DirectML adapter count")
    # Some Windows drivers include a trailing C-string terminator in the name.
    names = [dml.device_name(i).rstrip("\x00").strip() for i in range(count)]
    matches = [i for i, name in enumerate(names)
               if re.fullmatch(r"Intel(?:\(R\))?\s+UHD\s+Graphics\s+620", name, re.I)]
    if len(matches) != 1:
        raise RuntimeError("expected one Intel UHD Graphics 620 DirectML adapter")
    index = matches[0]
    device = dml.device(index)
    if device.type != "privateuseone" or device.index != index:
        raise RuntimeError("unexpected DirectML device")
    return index, names[index], device


def train(torch, device, request):
    # Explicit gradients for mean squared error avoid a backward graph on shared memory.
    x = torch.tensor([row[0] for row in request["features"]], dtype=torch.float32).to(device)
    y = torch.tensor(request["targets"], dtype=torch.float32).to(device)
    w = torch.zeros(1, dtype=torch.float32).to(device)
    b = torch.zeros(1, dtype=torch.float32).to(device)
    step = 2 * request["learningRate"]
    for _ in range(request["epochs"]):
        error = x * w + b - y
        w = w - (error * x).mean() * step
        b = b - error.mean() * step
    error = x * w + b - y
    tensors = (w, b, (error * error).mean())
    if any(t.device != device for t in tensors):
        raise RuntimeError("training left the selected DirectML device")
    values = [float(t.cpu().item()) for t in tensors]
    expected = (1.758315, 0.558448, 0.075109)
    if not all(math.isclose(a, b, abs_tol=0.001) for a, b in zip(values, expected)):
        raise RuntimeError("unexpected training result")
    return {"schemaVersion": 1, "device": "directml", "epochs": request["epochs"],
            "weights": [values[0]], "bias": values[1], "meanSquaredError": values[2]}


def main():
    if sys.argv[1:] not in (["--smoke"], ["--run"]):
        raise ValueError("expected --smoke or --run")
    smoke = sys.argv[1] == "--smoke"
    request = SAMPLE if smoke else parse_request(sys.stdin.buffer.read(32769))
    import torch
    import torch_directml

    warnings.filterwarnings("error", message=".*(fall back|fallback|not currently supported).*")
    index, name, device = select_adapter(torch_directml)
    if smoke:
        x = torch.arange(256, dtype=torch.float32).to(device)
        squared = x * x
        if squared.device != device or squared.cpu().tolist() != [i*i for i in range(256)]:
            raise RuntimeError("DirectML square check failed")
    result = train(torch, device, request)
    if smoke:
        result = {"schemaVersion": 1, "backend": "directml", "verifiedValues": 256,
                  "adapterIndex": index, "adapterName": name, "torchVersion": torch.__version__,
                  "directmlVersion": version("torch-directml")}
    print(json.dumps(result, allow_nan=False))


if __name__ == "__main__":
    main()
