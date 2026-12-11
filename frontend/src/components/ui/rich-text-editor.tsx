"use client";

import { useEditor, EditorContent } from "@tiptap/react";
import StarterKit from "@tiptap/starter-kit";
import TextAlign from "@tiptap/extension-text-align";
import { TextStyle } from "@tiptap/extension-text-style";
import Color from "@tiptap/extension-color";
import Underline from "@tiptap/extension-underline";
import Highlight from "@tiptap/extension-highlight";
import Image from "@tiptap/extension-image";
import Link from "@tiptap/extension-link";
import { useEffect, useState } from "react";

// ── Toolbar Icons ─────────────────────────────────────────────────────────────

function TB({ title, active, onClick, children }: { title: string; active?: boolean; onClick: () => void; children: React.ReactNode }) {
    return (
        <button
            type="button"
            title={title}
            onClick={onClick}
            className={`inline-flex items-center justify-center w-7 h-7 rounded text-sm transition-colors ${active
                ? "bg-indigo-600 text-white"
                : "text-slate-700 hover:bg-slate-100"
                }`}
        >
            {children}
        </button>
    );
}

function Sep() {
    return <div className="w-px h-5 bg-slate-200 mx-0.5 shrink-0" />;
}

// ── Main component ─────────────────────────────────────────────────────────────

interface RichTextEditorProps {
    value: string;        // HTML string (body fragment)
    onChange: (html: string) => void;
    onUploadImage?: (file: File) => Promise<string>;
    variant?: "document" | "lms";
    minHeightClass?: string;
}

export function RichTextEditor({
    value,
    onChange,
    onUploadImage,
    variant = "document",
    minHeightClass,
}: RichTextEditorProps) {
    const [uploadingImage, setUploadingImage] = useState(false);
    const [imageError, setImageError] = useState<string | null>(null);
    const isLms = variant === "lms";

    const editor = useEditor({
        extensions: [
            StarterKit.configure({ heading: { levels: [1, 2, 3] } }),
            TextAlign.configure({ types: ["heading", "paragraph"] }),
            TextStyle,
            Color,
            Underline,
            Highlight.configure({ multicolor: true }),
            Image.configure({ inline: false, allowBase64: !onUploadImage }),
            Link.configure({ openOnClick: false }),
        ],
        content: value,
        immediatelyRender: false,
        onUpdate: ({ editor }) => onChange(editor.getHTML()),
        editorProps: {
            attributes: {
                class: isLms
                    ? `${minHeightClass ?? "min-h-[180px]"} px-4 py-3 focus:outline-none text-slate-800 text-sm leading-relaxed prose prose-slate max-w-none`
                    : `${minHeightClass ?? "min-h-[400px]"} px-12 py-10 focus:outline-none text-slate-800 text-[13px] leading-relaxed`,
                ...(isLms ? {} : { style: "font-family: 'Times New Roman', serif;" }),
            },
        },
    });

    // Sync external value changes (e.g. Reset to Default)
    useEffect(() => {
        if (editor && value !== editor.getHTML()) {
            editor.commands.setContent(value);
        }
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [value]);

    if (!editor) return null;

    const addImage = () => {
        const input = document.createElement("input");
        input.type = "file";
        input.accept = onUploadImage ? "image/jpeg,image/png,image/webp" : "image/*";
        input.onchange = async () => {
            const file = input.files?.[0];
            if (!file) return;
            setImageError(null);
            if (onUploadImage) {
                setUploadingImage(true);
                try {
                    const uploadedUrl = await onUploadImage(file);
                    if (uploadedUrl) {
                        editor.chain().focus().setImage({ src: uploadedUrl, alt: file.name }).run();
                    }
                } catch (err) {
                    setImageError(err instanceof Error ? err.message : "Gagal mengunggah gambar.");
                } finally {
                    setUploadingImage(false);
                }
                return;
            }
            const reader = new FileReader();
            reader.onload = (e) => {
                const src = e.target?.result as string;
                if (src) editor.chain().focus().setImage({ src }).run();
            };
            reader.readAsDataURL(file);
        };
        input.click();
    };

    return (
        <div className="rounded-xl border border-slate-200 overflow-hidden shadow-sm flex flex-col bg-white">
            {/* ── Toolbar ── */}
            <div className="flex flex-wrap items-center gap-0.5 px-3 py-2 bg-slate-50 border-b border-slate-200 sticky top-0 z-10">

                {/* Headings */}
                <select
                    className="h-7 rounded border border-slate-200 text-xs px-1 text-slate-700 bg-white focus:outline-none mr-1"
                    value={
                        editor.isActive("heading", { level: 1 }) ? "1" :
                            editor.isActive("heading", { level: 2 }) ? "2" :
                                editor.isActive("heading", { level: 3 }) ? "3" : "p"
                    }
                    onChange={(e) => {
                        const v = e.target.value;
                        if (v === "p") editor.chain().focus().setParagraph().run();
                        else editor.chain().focus().toggleHeading({ level: Number(v) as 1 | 2 | 3 }).run();
                    }}
                >
                    <option value="p">Paragraf</option>
                    <option value="1">Judul 1</option>
                    <option value="2">Judul 2</option>
                    <option value="3">Judul 3</option>
                </select>

                <Sep />

                {/* Text style */}
                <TB title="Bold" active={editor.isActive("bold")} onClick={() => editor.chain().focus().toggleBold().run()}><b>B</b></TB>
                <TB title="Italic" active={editor.isActive("italic")} onClick={() => editor.chain().focus().toggleItalic().run()}><i>I</i></TB>
                <TB title="Underline" active={editor.isActive("underline")} onClick={() => editor.chain().focus().toggleUnderline().run()}><u className="underline">U</u></TB>
                <TB title="Strikethrough" active={editor.isActive("strike")} onClick={() => editor.chain().focus().toggleStrike().run()}><s>S</s></TB>

                <Sep />

                {/* Font colour */}
                <label title="Warna Teks" className="inline-flex items-center justify-center w-7 h-7 rounded hover:bg-slate-100 cursor-pointer relative overflow-hidden">
                    <span className="text-xs font-bold" style={{ color: editor.getAttributes("textStyle").color ?? "#1e293b" }}>A</span>
                    <input
                        type="color"
                        className="absolute inset-0 opacity-0 cursor-pointer"
                        defaultValue="#1e293b"
                        onChange={(e) => editor.chain().focus().setColor(e.target.value).run()}
                    />
                </label>

                {/* Highlight colour */}
                <label title="Sorot" className="inline-flex items-center justify-center w-7 h-7 rounded hover:bg-slate-100 cursor-pointer relative overflow-hidden">
                    <span className="text-xs" style={{ background: "#fef08a", padding: "0 2px" }}>⬛</span>
                    <input
                        type="color"
                        className="absolute inset-0 opacity-0 cursor-pointer"
                        defaultValue="#fef08a"
                        onChange={(e) => editor.chain().focus().toggleHighlight({ color: e.target.value }).run()}
                    />
                </label>

                <Sep />

                {/* Alignment */}
                <TB title="Kiri" active={editor.isActive({ textAlign: "left" })} onClick={() => editor.chain().focus().setTextAlign("left").run()}>
                    <svg viewBox="0 0 16 16" fill="currentColor" className="size-3.5"><rect x="2" y="3" width="12" height="1.5" rx="0.75" /><rect x="2" y="7" width="8" height="1.5" rx="0.75" /><rect x="2" y="11" width="10" height="1.5" rx="0.75" /></svg>
                </TB>
                <TB title="Tengah" active={editor.isActive({ textAlign: "center" })} onClick={() => editor.chain().focus().setTextAlign("center").run()}>
                    <svg viewBox="0 0 16 16" fill="currentColor" className="size-3.5"><rect x="2" y="3" width="12" height="1.5" rx="0.75" /><rect x="4" y="7" width="8" height="1.5" rx="0.75" /><rect x="3" y="11" width="10" height="1.5" rx="0.75" /></svg>
                </TB>
                <TB title="Kanan" active={editor.isActive({ textAlign: "right" })} onClick={() => editor.chain().focus().setTextAlign("right").run()}>
                    <svg viewBox="0 0 16 16" fill="currentColor" className="size-3.5"><rect x="2" y="3" width="12" height="1.5" rx="0.75" /><rect x="6" y="7" width="8" height="1.5" rx="0.75" /><rect x="4" y="11" width="10" height="1.5" rx="0.75" /></svg>
                </TB>
                <TB title="Rata Kanan-Kiri" active={editor.isActive({ textAlign: "justify" })} onClick={() => editor.chain().focus().setTextAlign("justify").run()}>
                    <svg viewBox="0 0 16 16" fill="currentColor" className="size-3.5"><rect x="2" y="3" width="12" height="1.5" rx="0.75" /><rect x="2" y="7" width="12" height="1.5" rx="0.75" /><rect x="2" y="11" width="12" height="1.5" rx="0.75" /></svg>
                </TB>

                <Sep />

                {/* Lists */}
                <TB title="Bullet List" active={editor.isActive("bulletList")} onClick={() => editor.chain().focus().toggleBulletList().run()}>
                    <svg viewBox="0 0 16 16" fill="currentColor" className="size-3.5"><circle cx="3" cy="4" r="1.2" /><rect x="6" y="3" width="8" height="1.5" rx="0.75" /><circle cx="3" cy="8" r="1.2" /><rect x="6" y="7" width="8" height="1.5" rx="0.75" /><circle cx="3" cy="12" r="1.2" /><rect x="6" y="11" width="5" height="1.5" rx="0.75" /></svg>
                </TB>
                <TB title="Numbered List" active={editor.isActive("orderedList")} onClick={() => editor.chain().focus().toggleOrderedList().run()}>
                    <svg viewBox="0 0 16 16" fill="currentColor" className="size-3.5"><text x="1.5" y="5.5" fontSize="4.5" fontFamily="sans-serif">1.</text><rect x="6" y="3" width="8" height="1.5" rx="0.75" /><text x="1.5" y="10" fontSize="4.5" fontFamily="sans-serif">2.</text><rect x="6" y="8" width="8" height="1.5" rx="0.75" /><text x="1.5" y="14.5" fontSize="4.5" fontFamily="sans-serif">3.</text><rect x="6" y="12.5" width="5" height="1.5" rx="0.75" /></svg>
                </TB>

                <Sep />

                {/* Image */}
                <TB title="Sisipkan Gambar" onClick={addImage}>
                    <svg viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.3" className="size-3.5">
                        <rect x="1.5" y="2" width="13" height="12" rx="1.5" />
                        <circle cx="5.5" cy="6" r="1.2" />
                        <path d="M1.5 12l4-4 3 3 2-2 4 4" />
                    </svg>
                </TB>

                <Sep />

                {/* Undo / Redo */}
                <TB title="Undo" onClick={() => editor.chain().focus().undo().run()}>
                    <svg viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.5" className="size-3.5"><path d="M3 7.5 C3 4.5 6 2 9 3.5 C11 4.5 13 6.5 13 9 C13 11.5 11 14 8 14" /><path d="M3 4v4h4" fill="currentColor" strokeLinecap="round" strokeLinejoin="round" /></svg>
                </TB>
                <TB title="Redo" onClick={() => editor.chain().focus().redo().run()}>
                    <svg viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.5" className="size-3.5"><path d="M13 7.5 C13 4.5 10 2 7 3.5 C5 4.5 3 6.5 3 9 C3 11.5 5 14 8 14" /><path d="M13 4v4H9" fill="currentColor" strokeLinecap="round" strokeLinejoin="round" /></svg>
                </TB>
            </div>

            {/* ── Page canvas ── */}
            {isLms ? (
                <div className="overflow-y-auto max-h-[380px] bg-white">
                    <EditorContent editor={editor} />
                </div>
            ) : (
                <div className="overflow-y-auto max-h-[500px] bg-slate-200 px-6 py-6">
                    <div
                        className="mx-auto shadow-md"
                        style={{
                            background: "white",
                            width: "210mm",
                            minHeight: "297mm",
                            position: "relative",
                        }}
                    >
                        <EditorContent editor={editor} />
                    </div>
                </div>
            )}

            {/* ── Status bar ── */}
            <div className="px-4 py-1.5 bg-slate-50 border-t border-slate-200 text-[11px] text-slate-500 flex items-center justify-between gap-2">
                <span>
                    {uploadingImage
                        ? "Mengunggah gambar..."
                        : imageError
                            ? imageError
                            : isLms
                                ? "Editor Materi LMS · Gambar diunggah aman ke penyimpanan sekolah"
                                : "Format A4 · Gunakan placeholder: {{StudentName}} dll."}
                </span>
                <span>{editor.storage.characterCount?.characters?.() ?? ""}</span>
            </div>
        </div>
    );
}
