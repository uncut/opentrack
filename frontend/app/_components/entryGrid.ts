export function gridTemplate(showTracker: boolean) {
  // # | Name | Era | Type | Quality | Leak | (Tracker) | Links
  return showTracker
    ? "3rem minmax(0,3fr) minmax(0,1.6fr) minmax(0,1fr) minmax(0,1.2fr) 6rem minmax(0,1.4fr) 4rem"
    : "3rem minmax(0,3fr) minmax(0,1.8fr) minmax(0,1fr) minmax(0,1.2fr) 6rem 4rem";
}
