# Design system

Based on UI/UX Pro Max searches for a healthcare app at high density, low variance and low motion (minimal style, app shell layout, healthcare palette, Fira pairing). The first search returned a dark theme with a luxury serif and was rejected as a poor match.

| Part | Choice |
|---|---|
| Layout | Grouped sidebar, status bar with patient search, work list, side panel for details and forms |
| Type | Fira Sans for text, Fira Code for IDs and readings. Served from the app, not from Google |
| Primary | `#0E7490`. The suggested `#0891B2` gives white text only 3.7:1, so it is used for accents and focus, not behind text |
| Surfaces | Page `#F1F8FA`, card white, border `#CFE3E9`, text `#12343F`, secondary text `#475569` |
| Status | Red for critical, amber for attention, green for stable or done, blue for in progress. Always with an icon or words, never colour alone |
| Density | 8px grid, 44px touch targets on touch screens, 36px with a mouse |
| Motion | 150-200ms, only to show where something came from. Off when the system asks for reduced motion |

Rules for every screen:

- One primary action per area. Irreversible actions name what they affect and need a second click.
- Forms keep what was typed after an error, and the error takes focus.
- Success is confirmed by a short message. Counts are announced with their meaning, not as bare numbers.
- Allergies are shown wherever medicines are ordered, dispensed or given.
- Wide tables scroll inside their own box; the page never scrolls sideways. On phones, rows with actions become labelled cards.
- Times use the 24-hour clock and the hospital's time zone, not the browser's.
