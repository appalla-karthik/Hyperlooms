"""Package the committed website for GoDaddy's single-app npm runtime."""

import json
import re
import subprocess
from io import BytesIO
from pathlib import Path
from zipfile import ZIP_DEFLATED, ZipFile

ROOT = Path(__file__).resolve().parents[1]
TARGET = ROOT / "dist" / "hyperlooms-godaddy.zip"


def manifest(package):
    # GoDaddy installs production dependencies before building the app.
    deps = dict(package["dependencies"])
    for name in ("typescript", "@types/node", "@types/react", "@types/react-dom",
                 "@tailwindcss/postcss", "tailwindcss"):
        deps[name] = package["devDependencies"][name]
    for name, version in deps.items():
        if not re.fullmatch(r"[~^]?\d+\.\d+\.\d+", version):
            raise ValueError(f"Review the dependency version for {name}")
        deps[name] = version.lstrip("^~")
    return {
        "name": "hyperlooms-web", "private": True, "version": package["version"],
        "type": "module",
        "scripts": {
            "dev": "npm run build && node ensure-build.mjs start",
            "build": "node ensure-build.mjs build --webpack",
            "prestart": "node ensure-build.mjs",
            "start": "node ensure-build.mjs start",
        },
        "dependencies": deps,
    }


def main():
    # Read only versioned inputs, never the checkout's local files or .env.
    source = subprocess.check_output([
        "git", "-c", "core.autocrlf=false", "archive", "--format=zip", "HEAD:apps/web",
        "package.json", "postcss.config.mjs", "tsconfig.json", "src", "public",
    ], cwd=ROOT)
    TARGET.parent.mkdir(exist_ok=True)
    with ZipFile(BytesIO(source)) as web, ZipFile(TARGET, "w", ZIP_DEFLATED) as out:
        for entry in web.infolist():
            name = entry.filename
            if entry.is_dir() or ".test." in name or name == "package.json":
                continue
            if name not in ("tsconfig.json", "postcss.config.mjs") and not (
                name.startswith("src/") and name.endswith((".ts", ".tsx", ".css", ".svg"))
                or name.startswith("public/") and name.endswith((".png", ".webp", ".svg"))
            ):
                raise ValueError(f"Review unexpected website file: {name}")
            out.writestr(name, web.read(name))
        package = manifest(json.loads(web.read("package.json")))
        out.writestr("package.json", json.dumps(package, indent=2) + "\n")
        for name in ("ensure-build.mjs", "next.config.mjs"):
            out.write(ROOT / "scripts" / "godaddy" / name, name)
    print(TARGET)


if __name__ == "__main__":
    main()
