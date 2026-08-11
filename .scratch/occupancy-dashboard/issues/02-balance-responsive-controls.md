# Balance responsive dashboard controls

Type: task
Status: resolved

## Question

How should the service-group controls and typical-profile analysis controls reflow without creating oversized or visually stranded controls at intermediate viewport widths?

## Validated direction

- Keep `BASEN`, `SAUNA`, and the optional sum as equal-width cards through tablet widths.
- Keep the sum separated on the right and align its numeric value to the card's right edge.
- Right-align the content-sized analysis range in the intermediate two-column toolbar.
- Reserve full-width service cards and stacked date inputs for narrow phone widths.
- Preserve keyboard focus, prevent horizontal overflow, and meet mobile input/tap-target sizing.

## Comments

- Reported from the live dashboard at a slightly narrow desktop viewport after the decoupled-time-controls deployment.

## Answer

The service row now stays as three compact 190 px cards from desktop through tablet widths. The total card is pushed to the right, while its tabular numeric value is aligned to the card's right edge. At the intermediate two-column breakpoint the analysis range keeps its intrinsic width and aligns to the toolbar's right edge; it only stretches once the toolbar becomes a single column.

Below 620 px, the service controls become equal full-width rows. Below 720 px, date inputs and the cohort/month controls use 44 px touch targets, date text uses a 16 px font, and the date inputs stack without horizontal overflow. Browser geometry checks covered 390, 480, 600, 620, 621, 720, 768, 900, 960, 1000, 1100, 1280, and 1480 px widths.
