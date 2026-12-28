"""Create an npm website upload from tracked web sources without any local secrets."""

import argparse
import json
import re
import subprocess
from pathlib import Path
from zipfile import ZIP_DEFLATED, ZipFile


ROOT = Path(__file__).resolve().parents[1]
WEB = ROOT / "apps" / "web"


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--private-preview", action="store_true",
                        help="Enable temporary login only for the registered Airo draft")
    args = parser.parse_args()
    package = json.loads((WEB / "package.json").read_text(encoding="utf-8"))
    deps = dict(package["dependencies"])
    for dep in ("typescript", "@types/node", "@types/react", "@types/react-dom",
                "@tailwindcss/postcss", "tailwindcss"):
        deps[dep] = package["devDependencies"][dep]
    for name, version in deps.items():
        pin = version.lstrip("^~")
        if not re.fullmatch(r"\d+\.\d+\.\d+", pin):
            raise ValueError(f"Review the version for {name} before packaging")
        deps[name] = pin
    manifest = {
        "name": "hyperlooms-web", "private": True, "version": package["version"],
        "type": "module",
        "scripts": {
            # Airo invokes dev for its cross-origin preview. Rebuild on each
            # preview restart so edits are served without a dev/HMR server.
            "dev": "npm run build && node ensure-build.mjs start",
            "build": "node ensure-build.mjs build --webpack",
            "prestart": "node ensure-build.mjs",
            "start": "node ensure-build.mjs start",
        },
        "dependencies": deps,
    }
    files = subprocess.check_output(
        ["git", "ls-files", "-z", "--", "src", "public"], cwd=WEB
    ).decode().split("\0")
    filename = "hyperlooms-airo-private.zip" if args.private_preview else "hyperlooms-airo.zip"
    target = ROOT / "dist" / filename
    target.parent.mkdir(exist_ok=True)
    with ZipFile(target, "w", compression=ZIP_DEFLATED) as archive:
        for name in files + ["postcss.config.mjs", "tsconfig.json"]:
            if not name or ".test." in name:
                continue
            if Path(name).suffix not in {".ts", ".tsx", ".css", ".webp", ".png",
                                         ".svg", ".mjs", ".json"}:
                raise ValueError(f"Unexpected website file: {name}")
            archive.write(WEB / name, name)
        archive.writestr("package.json", json.dumps(manifest, indent=2) + "\n")
        # Airo runs next start, whereas the monorepo Docker image uses standalone.
        archive.writestr("next.config.mjs", """export default {
  poweredByHeader: false, reactStrictMode: true, devIndicators: false,
};
""")
        launcher = """import { existsSync, statSync } from "node:fs";
// The preview runner may pass development mode into a production build.
if (!process.argv[2]) {
  const id = ".next/BUILD_ID";
  if (existsSync(id) && statSync(id).mtimeMs >= statSync(new URL(import.meta.url)).mtimeMs) process.exit(0);
  process.argv.push("build", "--webpack");
}
process.env.NODE_ENV = "production";
"""
        if args.private_preview:
            launcher += """
// Single-process draft only. Explicit host configuration always takes priority.
if (process.argv[2] === "start" &&
    !Object.keys(process.env).some(k => k.startsWith("HYPERLOOMS_WEB_"))) {
  const { randomBytes } = await import("node:crypto");
  Object.assign(process.env, {
    HYPERLOOMS_WEB_ORIGIN: "https://ld7ar408cr.preview.c24.airoapp.ai",
    HYPERLOOMS_WEB_OIDC_ISSUER: "https://hyperlooms-auth-mariadb-ru90.onrender.com/realms/hyperlooms",
    HYPERLOOMS_WEB_OIDC_CLIENT_ID: "hyperlooms-web",
    HYPERLOOMS_WEB_SIGNUP_ENABLED: "false",
    HYPERLOOMS_WEB_SESSION_KEY: randomBytes(32).toString("base64"),
  });
}
"""
        archive.writestr("ensure-build.mjs", launcher + 'await import("./node_modules/next/dist/bin/next");\n')
    print(target)


if __name__ == "__main__":
    main()
