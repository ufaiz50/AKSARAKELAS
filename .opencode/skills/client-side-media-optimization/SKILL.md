---
name: client-side-media-optimization
description: Client-side image compression, aspect-ratio cropping, and batch upload pipelines for student photos, assignment image attachments, and learning documentation.
---
# Client-Side Media Optimization for Student Photos & Assignment Attachments

School LMS and E-Raport workflows rely on photos (student profile photos, assignment image submissions, project/P5 documentation). Phone camera photos are typically 5MB to 15MB each, which exhausts school internet bandwidth and server storage.

## 1. Browser-Based Compression Pipeline
- Before triggering `multipart/form-data` upload, process images on the client side using HTML5 Canvas or WebAssembly:
  - Max dimension: 1600px width/height (maintains crisp print quality on A4).
  - Format conversion: Convert JPEG/PNG to WebP (or optimized JPEG if WebP unsupported).
  - Target file size: Compress to < 800 KB with 82%-85% quality factor.
- Keep processing on web workers or non-blocking canvas pipelines to avoid freezing the UI.

## 2. Interactive Crop & Aspect-Ratio Enforcement
- Kurikulum Merdeka report templates require consistent aspect ratios (e.g. 4:3 or 16:9) to prevent distorting PDF table cells.
- Provide teachers with quick crop handles or smart center-weighted cropping.

## 3. Upload State & Error Recovery
- Show per-photo upload progress bars (0% - 100%).
- Handle network drops gracefully with a single-click "Retry" button.
- Revoke `URL.createObjectURL()` memory references once uploads finish or preview unmounts.
