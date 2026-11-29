"""Fixed experimental DirectML smoke and bounded linear-regression recipe.

This script is embedded in the Go agent. It accepts JSON data, never Python code.
The private remote test lane runs this same recipe on trusted, bounded input.
It is not an isolation boundary or a general-purpose remote worker.
"""

import json
import math
import sys
from importlib.metadata import version


def fail(message):
    raise RuntimeError(message)


def unique_pairs(pairs):
    result = {}
    for key, value in pairs:
        if key in result:
            raise ValueError("duplicate JSON key")
        result[key] = value
    return result


def number(value):
    return (isinstance(value, (int, float)) and not isinstance(value, bool)
            and math.isfinite(value) and abs(value) <= 1000)


def parse_request(raw):
    if len(raw) > 1_048_576:
        raise ValueError("request exceeds 1 MiB")
    request = json.loads(raw.decode("utf-8"), object_pairs_hook=unique_pairs,
                         parse_constant=lambda _: fail("non-finite JSON number"))
    if not isinstance(request, dict) or set(request) != {
            "schemaVersion", "features", "targets", "epochs", "learningRate"}:
        raise ValueError("unexpected request fields")
    if type(request["schemaVersion"]) is not int or request["schemaVersion"] != 1:
        raise ValueError("unsupported request schema")
    features = request["features"]
    targets = request["targets"]
    if not isinstance(features, list) or not 2 <= len(features) <= 256:
        raise ValueError("features must have 2 to 256 rows")
    width = len(features[0]) if isinstance(features[0], list) else 0
    if not 1 <= width <= 64 or any(
            not isinstance(row, list) or len(row) != width
            or not all(number(value) for value in row) for row in features):
        raise ValueError("features must be a finite rectangular matrix")
    if not isinstance(targets, list) or len(targets) != len(features) or not all(
            number(value) for value in targets):
        raise ValueError("targets must match feature rows")
    if type(request["epochs"]) is not int or not 1 <= request["epochs"] <= 100:
        raise ValueError("epochs must be between 1 and 100")
    if not number(request["learningRate"]) or not 0 < request["learningRate"] <= 0.1:
        raise ValueError("learningRate must be in (0, 0.1]")
    return request


def select_discrete_amd(torch_directml):
    count = torch_directml.device_count()
    if not 1 <= count <= 16:
        fail("expected 1-16 DirectML adapters")
    names = [torch_directml.device_name(index) for index in range(count)]
    candidates = [index for index, name in enumerate(names)
                  if "AMD" in name.upper() and " RADEON" in name.upper()
                  and " RX " in name.upper()]
    if len(candidates) != 1:
        fail("expected exactly one AMD Radeon RX DirectML adapter; observed: "
             + ", ".join(names))
    index = candidates[0]
    return index, names[index], torch_directml.device(index)


def smoke(torch, device):
    values = torch.arange(256, dtype=torch.float32).to(device)
    squared = values * values
    if squared.device != device:
        fail("tensor left the DirectML device")
    result = squared.cpu().tolist()
    if len(result) != 256 or any(result[i] != float(i * i) for i in range(256)):
        fail("DirectML tensor result was incorrect")
    return {"schemaVersion": 1, "backend": "directml", "verifiedValues": 256}


def train(torch, device, request):
    features = torch.tensor(request["features"], dtype=torch.float32).to(device)
    targets = torch.tensor(request["targets"], dtype=torch.float32).view(-1, 1).to(device)
    weights = torch.zeros((features.shape[1], 1), dtype=torch.float32).to(device).requires_grad_()
    bias = torch.zeros(1, dtype=torch.float32).to(device).requires_grad_()
    for _ in range(request["epochs"]):
        prediction = features @ weights + bias
        loss = ((prediction - targets) ** 2).mean()
        if not math.isfinite(float(loss.detach().cpu().item())):
            fail("training diverged")
        loss.backward()
        with torch.no_grad():
            weights -= request["learningRate"] * weights.grad
            bias -= request["learningRate"] * bias.grad
        weights.grad = None
        bias.grad = None
    with torch.no_grad():
        final_loss = float(((features @ weights + bias - targets) ** 2).mean().cpu().item())
        result = {
            "schemaVersion": 1, "device": "directml", "epochs": request["epochs"],
            "weights": [float(value) for value in weights.view(-1).cpu().tolist()],
            "bias": float(bias.cpu().item()), "meanSquaredError": final_loss,
        }
    if not math.isfinite(final_loss) or not all(math.isfinite(x) for x in result["weights"]):
        fail("non-finite result")
    return result


def main():
    if len(sys.argv) != 2 or sys.argv[1] not in ("--smoke", "--run"):
        fail("expected --smoke or --run")
    import torch
    import torch_directml

    index, name, device = select_discrete_amd(torch_directml)
    if sys.argv[1] == "--smoke":
        result = smoke(torch, device)
        result.update({"adapterIndex": index, "adapterName": name,
                       "torchVersion": torch.__version__,
                       "directmlVersion": version("torch-directml")})
    else:
        result = train(torch, device, parse_request(sys.stdin.buffer.read(1_048_577)))
    print(json.dumps(result, allow_nan=False, sort_keys=True, separators=(",", ":")))


if __name__ == "__main__":
    main()
