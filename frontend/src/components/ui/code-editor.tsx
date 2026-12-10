"use client";

import CodeMirror from "@uiw/react-codemirror";
import { html } from "@codemirror/lang-html";
import { oneDark } from "@codemirror/theme-one-dark";
import { EditorView } from "@codemirror/view";

interface CodeEditorProps {
    value: string;
    onChange: (value: string) => void;
    minHeight?: string;
}

export function CodeEditor({ value, onChange, minHeight = "360px" }: CodeEditorProps) {
    return (
        <div className="rounded-xl overflow-hidden border border-slate-700 shadow-inner text-sm">
            <CodeMirror
                value={value}
                onChange={onChange}
                extensions={[
                    html(),
                    EditorView.lineWrapping,
                    EditorView.theme({
                        "&": { minHeight, fontSize: "12.5px" },
                        ".cm-scroller": { fontFamily: "'Fira Code', 'Cascadia Code', monospace" },
                    }),
                ]}
                theme={oneDark}
                basicSetup={{
                    lineNumbers: true,
                    foldGutter: true,
                    highlightActiveLine: true,
                    autocompletion: true,
                    bracketMatching: true,
                    indentOnInput: true,
                    tabSize: 2,
                }}
            />
        </div>
    );
}
