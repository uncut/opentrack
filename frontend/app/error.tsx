"use client"; // Error boundaries must be Client Components

import { useEffect } from "react";
import { Button } from "./_components/Button";
import { DangerBox } from "./_components/DangerBox";

// Backstop for anything the pages don't surface themselves. Production
// masks server error messages, so show the digest for log correlation
// instead of pretending nothing happened.
export default function Error({
  error,
  unstable_retry,
}: {
  error: Error & { digest?: string };
  unstable_retry: () => void;
}) {
  useEffect(() => {
    console.error(error);
  }, [error]);

  return (
    <div className="mx-auto max-w-6xl px-4 sm:px-6 pt-16 pb-12">
      <DangerBox role="alert" className="rounded-xl p-8 max-w-xl">
        <h1 className="text-lg font-semibold text-danger">
          This page failed to load.
        </h1>
        <p className="mt-2 text-sm text-muted">
          The API request behind this page threw an error instead of
          returning data.
        </p>
        <code className="block mt-3 font-mono text-[0.6875rem] text-danger/80 whitespace-pre-wrap break-all">
          {error.message}
          {error.digest ? `\ndigest: ${error.digest}` : ""}
        </code>
        <Button
          onClick={() => unstable_retry()}
          className="mt-5 h-9 px-4 text-[0.8125rem]"
        >
          Try again
        </Button>
      </DangerBox>
    </div>
  );
}
