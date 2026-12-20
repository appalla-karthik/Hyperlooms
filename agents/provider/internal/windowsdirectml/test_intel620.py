import json
import unittest
from types import SimpleNamespace

import intel620


class IntelTrialTests(unittest.TestCase):
    def test_only_dashboard_sample(self):
        sample = intel620.SAMPLE
        self.assertEqual(intel620.parse_request(json.dumps(sample, indent=2).encode()), sample)
        for patch in [{"epochs": 21}, {"features": [[True], [2], [3], [4]]}, {"code": "x"},
                      {"targets": [2, 4, 6, 9]}, {"learningRate": float("nan")}]:
            with self.assertRaises(ValueError):
                intel620.parse_request(json.dumps({**sample, **patch}).encode())
        with self.assertRaises(ValueError):
            intel620.parse_request(b'{"epochs":20,' + json.dumps(sample).encode()[1:])

    def test_windows_nul_terminated_adapter(self):
        name = "Intel(R) UHD Graphics 620"
        names = [name + "\x00"]
        device = SimpleNamespace(type="privateuseone", index=0)
        dml = SimpleNamespace(device_count=lambda: len(names), device_name=names.__getitem__,
                              device=lambda index: device)
        self.assertEqual(intel620.select_adapter(dml), (0, name, device))
        names.append(name)
        with self.assertRaises(RuntimeError):
            intel620.select_adapter(dml)
        names[:] = [name + "\x00other"]
        with self.assertRaises(RuntimeError):
            intel620.select_adapter(dml)

    def test_exact_device_no_cpu_or_ambiguous_match(self):
        names = ["Intel HD Graphics 520", "Intel(R) UHD Graphics 620"]
        device = SimpleNamespace(type="privateuseone", index=1)
        dml = SimpleNamespace(device_count=lambda: len(names), device_name=names.__getitem__,
                              device=lambda index: device)
        self.assertEqual(intel620.select_adapter(dml), (1, names[1], device))
        for field, invalid in [("index", 0), ("type", "cpu")]:
            previous = getattr(device, field)
            setattr(device, field, invalid)
            with self.assertRaises(RuntimeError):
                intel620.select_adapter(dml)
            setattr(device, field, previous)
        names.append("Intel UHD Graphics 620")
        with self.assertRaises(RuntimeError):
            intel620.select_adapter(dml)
        del names[1:]
        with self.assertRaises(RuntimeError):
            intel620.select_adapter(dml)
