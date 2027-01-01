// The camera of the scan page: which reader finds the QR code, how the
// camera is set up, and the loop that reads the frames. scan.js decides what
// a code means. A code is handed to onCode and goes nowhere else: it is not
// stored, logged or sent.
//
// Two readers find the code. The built-in one is the BarcodeDetector of the
// browser. The enhanced one is barcode-detector with zxing-wasm, loaded from
// this site the first time it is used (see static/js/vendor/VENDOR.md).
(() => {
  const KEY = "scan-scanner";
  const MODES = ["auto", "builtin", "enhanced"];

  const mode = () => {
    try {
      const v = localStorage.getItem(KEY);
      return MODES.includes(v) ? v : "enhanced";
    } catch {
      return "enhanced";
    }
  };
  // explicit is true when the person chose the reader: the default is not a choice.
  const explicit = () => {
    try {
      return MODES.includes(localStorage.getItem(KEY));
    } catch {
      return false;
    }
  };
  const setMode = (v) => {
    try {
      localStorage.setItem(KEY, v);
    } catch {
      // A browser without storage keeps the choice until the page closes.
    }
  };

  // A short reason for the person, from the error of the script or the wasm.
  const reasonOf = (err) => {
    const m = String((err && err.message) || err || "");
    // A network error first: its text can name the wasm file too.
    if (/did not load|fetch|network|load failed|offline|404|not found/i.test(m)) {
      return "the file did not load";
    }
    if (
      typeof WebAssembly === "undefined" ||
      (err && (err.name === "CompileError" || err.name === "LinkError")) ||
      /CompileError|LinkError|WebAssembly is off|Refused to compile/i.test(m)
    ) {
      return "this browser blocks WebAssembly";
    }
    return "an error";
  };

  const hasBuiltin = async () => {
    if (!("BarcodeDetector" in globalThis)) {
      return false;
    }
    try {
      return (await BarcodeDetector.getSupportedFormats()).includes("qr_code");
    } catch {
      return false;
    }
  };

  // ---- the enhanced reader ----

  let enhancedReady = null;
  const loadScript = (src) =>
    new Promise((resolve, reject) => {
      const s = document.createElement("script");
      s.src = src;
      s.onload = resolve;
      s.onerror = () => reject(new Error("The enhanced scanner did not load."));
      document.head.append(s);
    });
  // The script and the wasm come from this site, never from a CDN: the
  // library points at one by default, so the wasm address is set here.
  const loadEnhanced = (urls) => {
    enhancedReady ??= (async () => {
      await loadScript(urls.script);
      const api = globalThis.BarcodeDetectionAPI;
      const locateFile = (name) => (name.endsWith(".wasm") ? urls.wasm : name);
      await api.prepareZXingModule({ overrides: { locateFile }, fireImmediately: true });
      return api;
    })().catch((err) => {
      enhancedReady = null;
      throw err;
    });
    return enhancedReady;
  };

  const MAX_WIDTH = 960;
  const CROP_AFTER = 1000;

  // The enhanced detector reads a downscaled frame. When nothing was found
  // for a second it also reads the centre of the frame at full size, for a
  // code that is held close and looks small.
  const enhancedDetector = (api) => {
    const det = new api.BarcodeDetector({ formats: ["qr_code"] });
    const canvas = document.createElement("canvas");
    const g = canvas.getContext("2d", { willReadFrequently: true });
    let emptySince = Date.now();
    const read = async (video, sx, sy, sw, sh) => {
      const w = Math.min(MAX_WIDTH, sw);
      canvas.width = w;
      canvas.height = Math.max(1, Math.round((w * sh) / sw));
      g.drawImage(video, sx, sy, sw, sh, 0, 0, canvas.width, canvas.height);
      return det.detect(g.getImageData(0, 0, canvas.width, canvas.height));
    };
    return {
      name: "enhanced",
      async detect(video) {
        const vw = video.videoWidth;
        const vh = video.videoHeight;
        if (!vw || !vh) {
          return [];
        }
        let found = await read(video, 0, 0, vw, vh);
        if (found.length === 0 && Date.now() - emptySince > CROP_AFTER) {
          const cw = Math.round(vw / 2);
          const ch = Math.round(vh / 2);
          found = await read(video, Math.round((vw - cw) / 2), Math.round((vh - ch) / 2), cw, ch);
        }
        if (found.length > 0) {
          emptySince = Date.now();
        }
        return found.map((b) => b.rawValue);
      },
    };
  };

  const builtinDetector = () => {
    const det = new BarcodeDetector({ formats: ["qr_code"] });
    return {
      name: "built-in",
      async detect(video) {
        return (await det.detect(video)).map((b) => b.rawValue);
      },
    };
  };

  // ---- the camera ----

  // The camera asks for the back camera at 1280x720, and for 1920x1080 when
  // the track can do it. Each setting after the start is optional: a failure
  // leaves the camera as it is.
  const setUp = async (track) => {
    const caps = track.getCapabilities ? track.getCapabilities() : {};
    const modes = caps.focusMode || [];
    try {
      if (caps.width && caps.height && caps.width.max >= 1920 && caps.height.max >= 1080) {
        await track.applyConstraints({ width: { ideal: 1920 }, height: { ideal: 1080 } });
      }
    } catch {
      // The size stays as it was.
    }
    if (modes.includes("continuous")) {
      try {
        await track.applyConstraints({ advanced: [{ focusMode: "continuous" }] });
      } catch {
        // The camera keeps its own focus.
      }
    }
    return {
      // Only a camera that can focus once, or on a point, answers a tap.
      canFocus: modes.includes("single-shot") || "pointsOfInterest" in caps,
      caps,
    };
  };

  // Tap to focus: the point of interest when the camera has it, else a
  // single focus that goes back to continuous.
  const tapFocus = async (track, caps, x, y) => {
    const modes = caps.focusMode || [];
    try {
      if ("pointsOfInterest" in caps) {
        await track.applyConstraints({
          advanced: [
            {
              pointsOfInterest: [{ x, y }],
              focusMode: modes.includes("single-shot") ? "single-shot" : "continuous",
            },
          ],
        });
      } else if (modes.includes("single-shot")) {
        await track.applyConstraints({ advanced: [{ focusMode: "single-shot" }] });
        if (modes.includes("continuous")) {
          setTimeout(() => {
            track.applyConstraints({ advanced: [{ focusMode: "continuous" }] }).catch(() => {});
          }, 1500);
        }
      }
    } catch {
      // A camera that refuses the focus keeps its own.
    }
  };

  // The point of a tap in the picture, from 0 to 1, with the bars of a
  // letterboxed video left out.
  const pointOf = (video, e) => {
    const r = video.getBoundingClientRect();
    const vw = video.videoWidth || r.width;
    const vh = video.videoHeight || r.height;
    const scale = Math.min(r.width / vw, r.height / vh);
    const w = vw * scale;
    const h = vh * scale;
    const x = (e.clientX - r.left - (r.width - w) / 2) / w;
    const y = (e.clientY - r.top - (r.height - h) / 2) / h;
    return { x: Math.min(1, Math.max(0, x)), y: Math.min(1, Math.max(0, y)) };
  };

  // open starts the camera and the reader. It returns a session with stop(),
  // run(onCode), name (the reader in use), mode (the choice it was opened
  // with), ended, canFocus. onEnded runs when the
  // camera ends by itself. It throws a message for the person when it cannot.
  const open = async ({ video, urls, onStatus, onEnded }) => {
    const want = mode();
    let detector;
    let fellBack = false;
    if (want === "builtin" || (want === "auto" && (await hasBuiltin()))) {
      if (!(await hasBuiltin())) {
        throw new Error("This browser has no built-in QR reader. Choose Enhanced or Auto.");
      }
      detector = builtinDetector();
    } else {
      onStatus?.("Loading the enhanced scanner…");
      try {
        if (typeof WebAssembly === "undefined") {
          throw new Error("WebAssembly is off");
        }
        detector = enhancedDetector(await loadEnhanced(urls));
      } catch (err) {
        // Enhanced needs the script and WebAssembly. Without them, the reader of
        // the browser still works, so the default does not leave a person stuck.
        if (!(await hasBuiltin())) {
          throw new Error(`The enhanced scanner did not load (${reasonOf(err)}).`);
        }
        if (want === "enhanced" && explicit()) {
          throw new Error(`The enhanced scanner did not load (${reasonOf(err)}). Choose Built-in.`);
        }
        detector = builtinDetector();
        fellBack = true;
      }
    }

    const stream = await navigator.mediaDevices.getUserMedia({
      video: { facingMode: "environment", width: { ideal: 1280 }, height: { ideal: 720 } },
    });
    const track = stream.getVideoTracks()[0];
    let stopped = false;
    let ended = false;
    let timer = 0;
    let frame = 0;
    let onTap = null;
    let starting = true;
    const stop = () => {
      stopped = true;
      if (onTap) {
        video.removeEventListener("click", onTap);
      }
      clearInterval(timer);
      if (frame && video.cancelVideoFrameCallback) {
        video.cancelVideoFrameCallback(frame);
      }
      for (const t of stream.getTracks()) {
        t.stop();
      }
      video.srcObject = null;
    };
    for (const t of stream.getTracks()) {
      t.addEventListener("ended", () => {
        ended = true;
        // During the start the caller finds this out from session.ended: a stop
        // now would break the play() that is on its way.
        if (!starting) {
          stop();
          onEnded?.();
        }
      });
    }
    try {
      video.srcObject = stream;
      await video.play();
    } catch (err) {
      stop();
      throw err;
    }
    const { canFocus, caps } = track ? await setUp(track) : { canFocus: false, caps: {} };
    onTap = (e) => {
      if (canFocus && track) {
        const p = pointOf(video, e);
        tapFocus(track, caps, p.x, p.y);
      }
    };
    if (!stopped) {
      video.addEventListener("click", onTap);
    }
    starting = false;

    return {
      name: detector.name,
      mode: want,
      fellBack,
      canFocus,
      // ended is true when a track ended by itself, for example during the start.
      get ended() {
        return ended;
      },
      stop,
      // run reads frames until stop. A read waits for the one before it, and
      // the enhanced reader also waits 150 ms between two reads.
      run(onCode) {
        let busy = false;
        let last = 0;
        const gap = detector.name === "enhanced" ? 150 : 300;
        const tick = async () => {
          if (stopped || busy || video.readyState < 2 || Date.now() - last < gap) {
            return;
          }
          busy = true;
          last = Date.now();
          try {
            const codes = await detector.detect(video);
            if (!stopped) {
              onCode(codes);
            }
          } catch {
            // A frame that cannot be read is skipped.
          } finally {
            busy = false;
          }
        };
        if (video.requestVideoFrameCallback) {
          const next = () => {
            if (stopped) {
              return;
            }
            tick();
            frame = video.requestVideoFrameCallback(next);
          };
          frame = video.requestVideoFrameCallback(next);
        } else {
          timer = setInterval(tick, gap);
        }
      },
    };
  };

  globalThis.scanCamera = { open, mode, setMode };
})();
