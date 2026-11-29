import importlib.util
import json
from pathlib import Path
import unittest


spec = importlib.util.spec_from_file_location("windows_directml_recipe", Path(__file__).with_name("recipe.py"))
recipe = importlib.util.module_from_spec(spec)
spec.loader.exec_module(recipe)


class FakeDirectML:
    def __init__(self, names):
        self.names = names

    def device_count(self):
        return len(self.names)

    def device_name(self, index):
        return self.names[index]

    def device(self, index):
        return f"privateuseone:{index}"


class RecipeContractTests(unittest.TestCase):
    def setUp(self):
        self.request = {"schemaVersion": 1, "features": [[1], [2], [3]],
                        "targets": [2, 4, 6], "epochs": 3, "learningRate": 0.01}

    def test_bounded_request(self):
        self.assertEqual(recipe.parse_request(json.dumps(self.request).encode()), self.request)
        for raw in (b'{"schemaVersion":1,"schemaVersion":1}',
                    json.dumps({**self.request, "epochs": 101}).encode(),
                    json.dumps({**self.request, "features": [[1], [2, 3]]}).encode(),
                    b" " * 1_048_577):
            with self.subTest(raw=raw[:32]), self.assertRaises((ValueError, json.JSONDecodeError)):
                recipe.parse_request(raw)

    def test_selects_discrete_amd_not_integrated_gpu(self):
        backend = FakeDirectML(["AMD Radeon(TM) Graphics", "AMD Radeon(TM) RX 6500M"])
        self.assertEqual(recipe.select_discrete_amd(backend),
                         (1, "AMD Radeon(TM) RX 6500M", "privateuseone:1"))
        with self.assertRaises(RuntimeError):
            recipe.select_discrete_amd(FakeDirectML(["AMD Radeon(TM) Graphics"]))


if __name__ == "__main__":
    unittest.main()
