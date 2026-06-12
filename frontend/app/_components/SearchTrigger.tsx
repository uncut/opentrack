"use client";

import { useEffect, useState } from "react";
import { CommandPalette } from "./CommandPalette";
import { SearchIcon } from "./icons";
import { Kbd } from "./Kbd";

type Props = {
  size?: "sm" | "lg";
  placeholder?: string;
};

export function SearchTrigger({
  size = "sm",
  placeholder = "Search trackers — song, era, type…",
}: Props) {
  const [open, setOpen] = useState(false);
  const [mac, setMac] = useState(false);

  useEffect(() => {
    setMac(/Mac|iPhone|iPad/i.test(navigator.platform));
  }, []);

  useEffect(() => {
    function onKey(e: KeyboardEvent) {
      const target = e.target as HTMLElement | null;
      const tag = target?.tagName ?? "";
      const editable =
        tag === "INPUT" ||
        tag === "TEXTAREA" ||
        tag === "SELECT" ||
        (target?.getAttribute("contenteditable") ?? "false") !== "false";

      if ((e.key === "k" || e.key === "K") && (e.metaKey || e.ctrlKey)) {
        e.preventDefault();
        setOpen((o) => !o);
        return;
      }
      if (e.key === "/" && !editable && !open) {
        e.preventDefault();
        setOpen(true);
      }
    }
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [open]);

  const tall = size === "lg";

  return (
    <>
      <button
        type="button"
        onClick={() => setOpen(true)}
        className={`
          group w-full flex items-center gap-2 rounded-lg border hairline bg-surface
          text-left hover:border-fg/30
          ${tall ? "h-12 px-4" : "h-10 px-3"}
        `}
      >
        <SearchIcon className="size-4 text-muted shrink-0" />
        <span className="flex-1 truncate text-faint text-[0.9375rem] max-sm:text-base">
          {placeholder}
        </span>
        <span className="hidden sm:flex items-center gap-1">
          <Kbd>{mac ? "⌘" : "ctrl"}</Kbd>
          <Kbd>K</Kbd>
        </span>
      </button>
      <CommandPalette open={open} onOpenChange={setOpen} />
    </>
  );
}
