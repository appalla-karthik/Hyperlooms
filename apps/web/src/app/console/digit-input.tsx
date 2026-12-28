import { useEffect, useState } from "react";
import styles from "./console.module.css";
import css from "./digit-input.module.css";

type Slot = {
  nodeId: string;
  displayName?: string;
  gpuModel?: string;
  directMlRecipeId?: string;
};
export function EligiblePCs({
  recipeId,
  selected,
  onSelection,
}: {
  recipeId: string;
  selected: string;
  onSelection: React.Dispatch<React.SetStateAction<string>>;
}) {
  const [slots, setSlots] = useState<Slot[] | null>();
  useEffect(() => {
    const controller = new AbortController();
    let ongoing = false;
    async function refresh() {
      if (ongoing) return;
      ongoing = true;
      try {
        const response = await fetch("/api/console/providers", {
          cache: "no-store",
          signal: AbortSignal.any([
            controller.signal,
            AbortSignal.timeout(12000),
          ]),
        });
        if (!response.ok) throw Error();
        const rows: Slot[] = await response.json();
        const current = rows.filter((p) => p.directMlRecipeId === recipeId);
        if (!controller.signal.aborted) {
          setSlots(current);
          onSelection((id) => (current.some((p) => p.nodeId === id) ? id : ""));
        }
      } catch {
        if (!controller.signal.aborted) {
          setSlots(null);
          onSelection("");
        }
      } finally {
        ongoing = false;
      }
    }
    void refresh();
    const id = setInterval(refresh, 10000);
    return () => {
      clearInterval(id);
      controller.abort();
      onSelection("");
    };
  }, [recipeId, onSelection]);
  return (
    <div className={css.eligible}>
      <label htmlFor="eligible-node">Eligible machines</label>
      <select
        name="machine"
        id="eligible-node"
        required
        value={selected}
        onChange={(event) => onSelection(event.target.value)}
      >
        <option value="">
          {slots === undefined
            ? "Checking availability…"
            : slots === null
              ? "Unable to check availability"
              : slots.length
                ? "Select a machine"
                : "No eligible machines online"}
        </option>
        {slots?.map((p) => (
          <option key={p.nodeId} value={p.nodeId}>
            {p.displayName || "PC " + p.nodeId.slice(0, 8)} · {p.gpuModel}
          </option>
        ))}
      </select>
      <small>
        Only reviewed PCs offering this exact recipe appear here. Allow one
        private job in the provider app to open a slot.
      </small>
    </div>
  );
}

const examples = [
  "01110100010000100010001000100011111",
  "11111100001000011110000010000111110",
  "01110100011000101110100011000101110",
];
export function DigitInput() {
  const [images, setImages] = useState(examples);
  const [error, setError] = useState("");
  const [page, setPage] = useState(0);
  async function read(file: File) {
    try {
      if (file.size > 4096) throw Error();
      const data: unknown = JSON.parse(await file.text());
      if (
        !data ||
        typeof data !== "object" ||
        !("images" in data) ||
        Object.keys(data).length !== 1 ||
        !Array.isArray(data.images) ||
        data.images.length < 1 ||
        data.images.length > 64 ||
        !data.images.every(
          (s: unknown) => typeof s === "string" && /^[01]{35}$/.test(s),
        )
      )
        throw Error();
      setImages(data.images);
      setError("");
      setPage(0);
    } catch {
      setError(
        "Choose a JSON file up to 4 KiB containing an images array of 1–64 strings. Each string needs exactly 35 binary pixels.",
      );
    }
  }
  return (
    <div className={css.panel}>
      <strong>Digit recognition</strong>
      <p>
        Classify 5 × 7 binary images. Use the examples, edit a pixel or import a
        public dataset. Only these pixels go to your chosen PC.
      </p>
      <div className={css.strip}>
        {images.slice(page * 4, page * 4 + 4).map((s, i) => (
          <div key={i} className={css.grid}>
            {s.split("").map((bit, j) => (
              <button
                type="button"
                key={j}
                aria-pressed={bit === "1"}
                aria-label={`Image ${page * 4 + i + 1}, pixel ${j + 1}`}
                onClick={() =>
                  setImages((rows) =>
                    rows.map((r, k) =>
                      k === page * 4 + i
                        ? s.slice(0, j) +
                          (bit === "0" ? "1" : "0") +
                          s.slice(j + 1)
                        : r,
                    ),
                  )
                }
              />
            ))}
          </div>
        ))}
      </div>
      <div className={css.line}>
        {images.length > 4 && (
          <button
            type="button"
            className={styles.textButton}
            disabled={page === 0}
            onClick={() => setPage(page - 1)}
          >
            Previous
          </button>
        )}
        <small>
          {page * 4 + 1}–{Math.min(images.length, (page + 1) * 4)} of{" "}
          {images.length} images
        </small>
        {images.length > 4 && (
          <button
            type="button"
            className={styles.textButton}
            disabled={(page + 1) * 4 >= images.length}
            onClick={() => setPage(page + 1)}
          >
            Next
          </button>
        )}
      </div>
      <label>
        Import images.json
        <input
          type="file"
          accept=".json,application/json"
          onChange={(e) => {
            const file = e.target.files?.[0];
            if (file) void read(file);
            e.target.value = "";
          }}
        />
      </label>
      <div className={css.line}>
        <a
          className={styles.textButton}
          href={
            "data:application/json," +
            encodeURIComponent(JSON.stringify({ images: examples }))
          }
          download="example-digits.json"
        >
          Example JSON ↓
        </a>
        <button
          type="button"
          className={styles.textButton}
          onClick={() => {
            setImages(examples);
            setError("");
            setPage(0);
          }}
        >
          Reset
        </button>
      </div>
      {error && <small role="alert">{error}</small>}
      <input
        type="hidden"
        name="digits"
        value={error ? "" : JSON.stringify({ images })}
      />
    </div>
  );
}
