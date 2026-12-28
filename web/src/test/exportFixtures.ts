// A client of the export for tests: an "About" sheet, a sheet with rows and an
// empty one.

import type { ExportClient, ExportPreview, ExportRequest } from "@/api/export";

export function previewFixture(workbook: string, over: Partial<ExportPreview> = {}): ExportPreview {
  return {
    note: "",
    names: { xlsx: `shop-${workbook}.xlsx`, csv: `shop-${workbook}-csv.zip`, json: `shop-${workbook}.json` },
    sheets: [
      { key: "about", title: "About", total: 1, columns: [{ key: "part", title: "Part" }, { key: "text", title: "Explanation" }], rows: [["This file", "shop"]] },
      { key: "first", title: "First", total: 1234, columns: [{ key: "path", title: "Path" }], rows: [["/a"], ["/b"]] },
      { key: "second", title: "Second", total: 0, columns: [{ key: "name", title: "Name" }], rows: [] },
    ],
    ...over,
  };
}

/** fakeExportClient records each preview's request as JSON, and each file's
 * format and sheet. */
export function fakeExportClient(asked: string[] = [], over: Partial<ExportPreview> = {}, file: () => Promise<Blob> = () => Promise.resolve(new Blob(["\uFEFFpath\n/a\n"]))): ExportClient {
  return {
    preview: (r: ExportRequest) => {
      asked.push(JSON.stringify(r));
      return Promise.resolve(previewFixture(r.workbook, over));
    },
    file: (r, format, sheet) => {
      asked.push(JSON.stringify({ ...r, format, ...(sheet === undefined ? {} : { sheet }) }));
      return file();
    },
  };
}
