// The export of a view: one icon button at the right end of the view's title
// row, and the dialog it opens. The same in Security, API, Schema and
// Decisions, and above the links of the architecture view.

import { Download } from "lucide-react";
import { useState } from "react";

import { httpExportClient, type ExportClient } from "@/api/export";
import { ExportDialog, type ExportDialogProps } from "@/components/export/ExportDialog";

export interface ExportButtonProps extends Omit<ExportDialogProps, "onClose" | "client"> {
  client?: ExportClient | undefined;
}

export function ExportButton({ client = httpExportClient, ...what }: ExportButtonProps) {
  const [open, setOpen] = useState(false);
  return (
    <>
      <button
        type="button"
        aria-label={what.title}
        title={what.title}
        className="grid size-8 flex-none place-items-center rounded-md border border-input bg-background outline-none hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring"
        onClick={() => {
          setOpen(true);
        }}
        data-testid="export-open"
      >
        <Download aria-hidden="true" className="size-4" />
      </button>
      {open && (
        <ExportDialog
          {...what}
          client={client}
          onClose={() => {
            setOpen(false);
          }}
        />
      )}
    </>
  );
}
