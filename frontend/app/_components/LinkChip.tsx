"use client";

import { hostnameOf } from "@/lib/format";

const SIZES = {
  sm: { chip: "h-7 pl-2 pr-2.5", label: "max-w-[24ch]" },
  md: { chip: "h-8 pl-2 pr-3", label: "max-w-[28ch]" },
};

export function LinkChip({
  href,
  size = "md",
}: {
  href: string;
  size?: keyof typeof SIZES;
}) {
  const s = SIZES[size];
  return (
    <a
      href={href}
      target="_blank"
      rel="noopener noreferrer"
      onClick={(e) => e.stopPropagation()}
      className={`inline-flex items-center gap-1.5 ${s.chip} rounded-full bg-accent-soft text-accent hover:bg-accent hover:text-accent-fg text-[0.75rem] font-medium`}
    >
      <svg
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        strokeWidth="1.6"
        className="size-3.5"
        aria-hidden
      >
        <path d="M10 14a4 4 0 0 0 5.66 0l3-3a4 4 0 1 0-5.66-5.66l-1 1" />
        <path d="M14 10a4 4 0 0 0-5.66 0l-3 3a4 4 0 1 0 5.66 5.66l1-1" />
      </svg>
      <span className={`truncate ${s.label}`}>{hostnameOf(href)}</span>
    </a>
  );
}
