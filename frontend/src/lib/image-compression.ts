/**
 * Client-side image compression and aspect ratio helper
 * Keeps image quality high while resizing to < 800 KB and standardizing dimensions.
 */
const MAX_FALLBACK_IMAGE_BYTES = 5 * 1024 * 1024;
const ALLOWED_IMAGE_MIME_TYPES = ["image/jpeg", "image/png", "image/webp"];
const COMPRESS_TIMEOUT_MS = 15_000;

function validateFallbackImage(file: File): File {
  const outType = file.type;
  if (!ALLOWED_IMAGE_MIME_TYPES.includes(outType)) {
    throw new Error(
      "Format foto tidak didukung. Gunakan foto berformat JPG, PNG, atau WebP."
    );
  }
  if (file.size > MAX_FALLBACK_IMAGE_BYTES) {
    throw new Error(
      "Ukuran foto terlalu besar (maksimal 5 MB). Pilih foto dengan ukuran lebih kecil."
    );
  }
  return file;
}

export async function compressImage(
  file: File,
  maxWidth = 1600,
  maxHeight = 1200,
  quality = 0.82
): Promise<File> {
  // If already under 600KB and in webp format, return directly
  if (file.size <= 600 * 1024 && file.type === "image/webp") {
    return file;
  }

  if (typeof document === "undefined" || typeof URL === "undefined") {
    return validateFallbackImage(file);
  }

  const objectUrl = URL.createObjectURL(file);
  let timeoutId: ReturnType<typeof setTimeout> | undefined;

  try {
    return await new Promise<File>((resolve, reject) => {
      let settled = false;
      const finishResolve = (result: File) => {
        if (settled) return;
        settled = true;
        resolve(result);
      };
      const finishReject = (err: unknown) => {
        if (settled) return;
        settled = true;
        reject(err instanceof Error ? err : new Error("Gagal memproses foto."));
      };
      const fallbackOrReject = () => {
        try {
          finishResolve(validateFallbackImage(file));
        } catch (err) {
          finishReject(err);
        }
      };

      timeoutId = setTimeout(() => {
        finishReject(
          new Error(
            "Proses kompresi foto terlalu lama. Coba pilih foto lain."
          )
        );
      }, COMPRESS_TIMEOUT_MS);

      const img = new Image();

      img.onload = () => {
        try {
          let width = img.naturalWidth || img.width;
          let height = img.naturalHeight || img.height;

          if (!width || !height) {
            fallbackOrReject();
            return;
          }

          // Calculate aspect-ratio preserving dimensions
          if (width > height) {
            if (width > maxWidth) {
              height = Math.max(1, Math.round((height * maxWidth) / width));
              width = maxWidth;
            }
          } else {
            if (height > maxHeight) {
              width = Math.max(1, Math.round((width * maxHeight) / height));
              height = maxHeight;
            }
          }

          const canvas = document.createElement("canvas");
          canvas.width = width;
          canvas.height = height;

          const ctx = canvas.getContext("2d");
          if (!ctx) {
            fallbackOrReject();
            return;
          }

          // Draw and compress
          ctx.drawImage(img, 0, 0, width, height);

          // Convert to WebP if supported
          const outputMime = "image/webp";
          canvas.toBlob(
            (blob) => {
              try {
                if (!blob) {
                  fallbackOrReject();
                  return;
                }
                const outType = blob.type || outputMime;
                if (!ALLOWED_IMAGE_MIME_TYPES.includes(outType)) {
                  finishReject(
                    new Error(
                      "Format foto tidak didukung. Gunakan foto berformat JPG, PNG, atau WebP."
                    )
                  );
                  return;
                }
                if (blob.size > MAX_FALLBACK_IMAGE_BYTES) {
                  finishReject(
                    new Error(
                      "Ukuran foto masih melebihi 5 MB. Pilih foto dengan resolusi lebih kecil."
                    )
                  );
                  return;
                }
                const ext =
                  outType === "image/png"
                    ? ".png"
                    : outType === "image/jpeg"
                      ? ".jpg"
                      : ".webp";
                const cleanFileName = file.name.replace(/\.[^/.]+$/, "") + ext;
                const compressedFile = new File([blob], cleanFileName, {
                  type: outType,
                  lastModified: Date.now(),
                });
                finishResolve(compressedFile);
              } catch (err) {
                finishReject(err);
              }
            },
            outputMime,
            quality
          );
        } catch (err) {
          finishReject(err);
        }
      };

      img.onerror = () => fallbackOrReject();
      img.onabort = () => fallbackOrReject();
      img.src = objectUrl;
    });
  } finally {
    if (timeoutId !== undefined) clearTimeout(timeoutId);
    URL.revokeObjectURL(objectUrl);
  }
}

export type CompressDataUrlOptions = {
  maxDimension?: number;
  maxBytes?: number;
  preserveTransparency?: boolean;
};

function readFileAsDataUrl(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => {
      if (typeof reader.result === "string") resolve(reader.result);
      else reject(new Error("Gagal membaca file gambar"));
    };
    reader.onerror = () => reject(new Error("Gagal membaca file gambar"));
    reader.readAsDataURL(file);
  });
}

function estimateDataUrlBytes(dataUrl: string): number {
  const commaIdx = dataUrl.indexOf(",");
  const base64 = commaIdx >= 0 ? dataUrl.slice(commaIdx + 1) : dataUrl;
  return Math.ceil((base64.length * 3) / 4);
}

/**
 * Compresses an uploaded image (logo, signature, stamp) into a base64 Data URL.
 * Resizes proportionally to at most `maxDimension` (default 800px), preserves alpha
 * transparency using PNG (compatible with both HTML and gofpdf), and iteratively
 * scales/compresses to keep payload under `maxBytes` (default 300 KB).
 */
export async function compressImageToDataUrl(
  file: File,
  options: CompressDataUrlOptions = {}
): Promise<string> {
  const {
    maxDimension = 800,
    maxBytes = 300 * 1024,
    preserveTransparency = true,
  } = options;

  if (typeof document === "undefined" || typeof window === "undefined") {
    return readFileAsDataUrl(file);
  }

  const objectUrl = URL.createObjectURL(file);
  try {
    const img = await new Promise<HTMLImageElement>((resolve, reject) => {
      const el = new Image();
      el.onload = () => resolve(el);
      el.onerror = () => reject(new Error("Gagal memuat gambar"));
      el.src = objectUrl;
    });

    const naturalWidth = img.naturalWidth || img.width || maxDimension;
    const naturalHeight = img.naturalHeight || img.height || maxDimension;

    let width = naturalWidth;
    let height = naturalHeight;
    if (Math.max(width, height) > maxDimension) {
      if (width >= height) {
        height = Math.max(1, Math.round((height * maxDimension) / width));
        width = maxDimension;
      } else {
        width = Math.max(1, Math.round((width * maxDimension) / height));
        height = maxDimension;
      }
    }

    const useJpeg = !preserveTransparency || file.type === "image/jpeg";
    const mime = useJpeg ? "image/jpeg" : "image/png";

    const renderToDataUrl = (w: number, h: number, quality?: number): string => {
      const canvas = document.createElement("canvas");
      canvas.width = w;
      canvas.height = h;
      const ctx = canvas.getContext("2d");
      if (!ctx) {
        throw new Error("Canvas context tidak tersedia");
      }
      if (useJpeg) {
        ctx.fillStyle = "#ffffff";
        ctx.fillRect(0, 0, w, h);
      } else {
        ctx.clearRect(0, 0, w, h);
      }
      ctx.drawImage(img, 0, 0, w, h);
      return quality !== undefined ? canvas.toDataURL(mime, quality) : canvas.toDataURL(mime);
    };

    if (useJpeg) {
      const qualities = [0.84, 0.74, 0.62, 0.5];
      let result = renderToDataUrl(width, height, qualities[0]);
      for (let i = 1; i < qualities.length && estimateDataUrlBytes(result) > maxBytes; i++) {
        result = renderToDataUrl(width, height, qualities[i]);
      }
      let curW = width;
      let curH = height;
      while (estimateDataUrlBytes(result) > maxBytes && Math.max(curW, curH) > 240) {
        curW = Math.max(1, Math.round(curW * 0.78));
        curH = Math.max(1, Math.round(curH * 0.78));
        result = renderToDataUrl(curW, curH, 0.65);
      }
      return result;
    }

    // PNG preserves alpha transparency (required for signature/stamp overlays & gofpdf).
    let curW = width;
    let curH = height;
    let result = renderToDataUrl(curW, curH);
    while (estimateDataUrlBytes(result) > maxBytes && Math.max(curW, curH) > 240) {
      curW = Math.max(1, Math.round(curW * 0.78));
      curH = Math.max(1, Math.round(curH * 0.78));
      result = renderToDataUrl(curW, curH);
    }
    return result;
  } catch {
    return readFileAsDataUrl(file);
  } finally {
    URL.revokeObjectURL(objectUrl);
  }
}
