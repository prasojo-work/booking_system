"use client";

import { PrintIcon } from "./icons";

export function PrintTicketButton() {
  return (
    <button
      type="button"
      onClick={() => window.print()}
      className="btn-outline gap-2 bg-paper text-xs"
    >
      <PrintIcon className="h-4 w-4" />
      Cetak / simpan PDF
    </button>
  );
}
