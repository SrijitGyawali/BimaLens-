# Metric definitions and comparison rules

- **Gross premium** is the canonical key for NIA's कुल बीमाशुल्क (total premium), not a claim that the regulator calls it gross written premium. The interface uses a short label; source terminology remains visible in the audit and workbook.
- **First-year premium** maps to प्रथम बीमाशुल्क (first premium); **renewal premium** maps to नवीकरण बीमाशुल्क. No separate insurer-level single-premium series is inferred.
- **Scope** is the conventional life insurer subtotal, including micro policies those insurers sold. It excludes the three dedicated micro-life licensees and the foreign-employment term pool. Market shares refer to this subtotal, not all insurance in Nepal.
- **Amounts** convert lakh NPR to NPR using Decimal ×100,000, then round half away from zero to whole rupees. Raw Excel values, units and coordinates remain available. Independent rounded amounts can differ from an independently rounded total; the audit observed a maximum NPR 2 difference. Stored values are never binary floating-point money.
- **Monthly premium** uses the report's explicit monthly C:E cells. It is not computed by subtracting FY totals. FYTD columns are deliberately excluded because Ashar has a material reconciliation difference.
- **Growth** is `(current monthly - previous monthly) / previous monthly × 100`. The immediately preceding fiscal month is required; missing or nonpositive baselines return unavailable. Direct monthly flows can compare Ashar and Shrawan across a fiscal reset. Current coverage does not support YoY; all displayed growth is MoM and may reflect seasonality.
- **Market share** is insurer premium divided by the comparable official subtotal ×100. No official total means no full-scope share. Industry totals are never insurers. **Share change** is current share minus previous share, in percentage points.
- **HHI (Herfindahl–Hirschman index)** is the sum of every insurer's squared gross premium share, in percent, so it runs from near 0 to 10,000 (one insurer). It is shown only when every insurer has a share against the official subtotal. **Top-three share** adds the three largest shares.
- **Renewal share** is renewal premium divided by total premium ×100, for the market or one insurer. It describes the premium mix; it is not a persistency ratio, which would need policy-level data.
- **Rank** orders insurers by reported monthly gross premium within one report.
- **Rule flags** mark absolute monthly growth at or above the configured threshold (default 25%) with a positive baseline. These are descriptive review flags, not evidence of fraud, statistical anomalies, or causation.
- **Policies issued** are monthly counts. **Active policies** are month-end stock and appear only in the six imported FY 2082/83 reports. Neither represents a unique insured-person count. Coverage percentages and average premium per policy are unavailable because a valid population definition is absent.

Every available result carries source IDs; comparisons carry both periods through the response and the source evidence. Missing values use null with a reason. Forecasts are outside this release.
