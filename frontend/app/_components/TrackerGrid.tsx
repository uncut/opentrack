// The responsive column ladder for the tracker index, shared by the real
// grid and its loading skeleton so the two never drift apart.
export function TrackerGrid({ children }: { children: React.ReactNode }) {
  return (
    <ul
      role="list"
      className="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-6 xl:grid-cols-8 gap-2.5"
    >
      {children}
    </ul>
  );
}
