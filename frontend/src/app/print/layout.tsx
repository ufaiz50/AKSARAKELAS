import { Metadata } from "next";

export const metadata: Metadata = {
    title: "Cetak Dokumen - Aksara Kelas",
};

export default function PrintLayout({
    children,
}: {
    children: React.ReactNode;
}) {
    return (
        <div className="min-h-screen bg-slate-200 print:bg-white text-slate-900 font-sans">
            <style
                dangerouslySetInnerHTML={{
                    __html: `
        @page {
          size: A4 portrait;
          margin: 15mm;
        }
        @page f4 {
          size: 215mm 330mm;
          margin: 15mm;
        }
        @media print {
          html, body {
            background: #ffffff !important;
            print-color-adjust: exact;
            -webkit-print-color-adjust: exact;
          }
          .no-print {
            display: none !important;
          }
          .print-f4 {
            page: f4;
            width: 215mm;
            min-height: 330mm;
          }
          .print-a4 {
            width: 210mm;
            min-height: 297mm;
          }
          .signature-block,
          .narrative-table,
          .narrative-block,
          .student-summary-card,
          table.narrative-table tr,
          .avoid-break {
            break-inside: avoid !important;
            page-break-inside: avoid !important;
          }
          .page-break {
            break-after: page;
            page-break-after: always;
          }
        }
      `,
                }}
            />
            <main className="mx-auto print:max-w-none print:w-full">
                {children}
            </main>
        </div>
    );
}

