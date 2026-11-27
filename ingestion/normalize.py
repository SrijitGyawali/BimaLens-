"""Normalize reviewed NIA monthly life XLSX reports into canonical staging JSON."""

import argparse
from datetime import datetime
from decimal import Decimal, ROUND_HALF_UP
from hashlib import sha256
import json
from pathlib import Path
import re
import sys
from urllib.parse import urlsplit

from openpyxl import load_workbook
from openpyxl.utils.exceptions import InvalidFileException

if __package__:
    from .fetch import official_workbook, validate_xlsx, write_json
else:
    from fetch import official_workbook, validate_xlsx, write_json


PARSER_VERSION = "nia-monthly-life/1"
DIGITS = str.maketrans("०१२३४५६७८९−", "0123456789-")
UNITS = {"NPR": 1, "lakh NPR": 100_000, "crore NPR": 10_000_000, "billion NPR": 1_000_000_000, "count": 1}
MISSING = {"", "-", "—", "–", "n/a", "na"}
MONTHS = {
    "साउन": (1, "Shrawan"),
    "भदौ": (2, "Bhadra"),
    "असोज": (3, "Ashwin"),
    "कार्तिक": (4, "Kartik"),
    "मंसिर": (5, "Mangsir"),
    "पौष": (6, "Poush"),
    "माघ": (7, "Magh"),
    "फागुन": (8, "Falgun"),
    "चैत्र": (9, "Chaitra"),
    "वैशाख": (10, "Baishak"),
    "जेठ": (11, "Jestha"),
    "असार": (12, "Ashar"),
}

# Keep the regulator's Nepali spelling as an explicit alias. A new or merged
# entity requires review and a deliberate identity entry.
INSURERS = {
    "राष्ट्रिय जीवन बीमा क. लि.": ("rastriya-jeevan-beema", "Rastriya Jeevan Beema"),
    "नेशनल लाईफ इ. कं.लि.": ("national-life", "National Life Insurance"),
    "नेपाल लाइफ इ. कम्पनी लि.": ("nepal-life", "Nepal Life Insurance"),
    "लाइफ इ. कर्पोरेशन (नेपाल) लि.": ("lic-nepal", "Life Insurance Corporation (Nepal)"),
    "मेट लाइफ": ("metlife", "MetLife"),
    "एशियन लाइफ इ. क. लि.": ("asian-life", "Asian Life Insurance"),
    "आइएमई लाइफ इ. क. लि.": ("ime-life", "IME Life Insurance"),
    "सन नेपाल लाइफ इ. क. लि.": ("sun-nepal-life", "Sun Nepal Life Insurance"),
    "रिलायबल नेपाल ला. इ. क. लि.": ("reliable-nepal-life", "Reliable Nepal Life Insurance"),
    "सिटिजन लाइफ इ. क. लि.": ("citizen-life", "Citizen Life Insurance"),
    "सुर्यज्योति लाइफ इ. क. लि.": ("suryajyoti-life", "SuryaJyoti Life Insurance"),
    "सानीमा रिलायन्स लाइफ इ. लि.": ("sanima-reliance-life", "Sanima Reliance Life Insurance"),
    "हिमालयन लाइफ इ.लि.": ("himalayan-life", "Himalayan Life Insurance"),
    "प्रभु महालक्ष्मी लाइफ इ. लि.": ("prabhu-mahalaxmi-life", "Prabhu Mahalaxmi Life Insurance"),
}
MONTHLY_HEADERS = {
    "C": ("प्रथम बीमाशुल्क", "first_year_premium", "lakh NPR", "flow"),
    "D": ("नवीकरण बीमाशुल्क", "renewal_premium", "lakh NPR", "flow"),
    "E": ("कुल बीमाशुल्क", "gross_premium", "lakh NPR", "flow"),
    "F": ("जारी बीमालेखको संख्या", "policies_issued", "count", "flow"),
}
# English month spellings seen in (or plausible for) the regulator's listing titles.
TITLE_MONTHS = {
    "shrawan": 1, "saun": 1, "bhadra": 2, "bhadau": 2, "ashwin": 3, "ashoj": 3, "asoj": 3,
    "kartik": 4, "kartika": 4, "mangsir": 5, "mangshir": 5, "poush": 6, "paush": 6, "push": 6,
    "magh": 7, "falgun": 8, "phalgun": 8, "chaitra": 9, "chait": 9,
    "baishak": 10, "baishakh": 10, "baisakh": 10, "jestha": 11, "jeth": 11,
    "ashar": 12, "asar": 12, "ashadh": 12, "asadh": 12,
}
SCOPE_WARNING = "Conventional life insurer subtotal includes their micro policies and excludes dedicated micro-life insurers and the foreign employment term life pool."


def clean(value):
    if value is None:
        return ""
    return " ".join(str(value).split()).translate(DIGITS)


def parse_decimal(value, raw_unit):
    if raw_unit not in UNITS:
        raise ValueError(f"Unsupported unit {raw_unit!r}")
    raw = clean(value)
    if raw.lower() in MISSING:
        return None
    grouped = r"(?:[0-9]+|[0-9]{1,3}(?:,[0-9]{3})+|[0-9]{1,2}(?:,[0-9]{2})+,[0-9]{3})"
    if not re.fullmatch(rf"[+-]?{grouped}(?:\.[0-9]+)?(?:[eE][+-]?[0-9]+)?", raw):
        raise ValueError(f"Invalid numeric cell {value!r}")
    number = Decimal(raw.replace(",", ""))
    if abs(number) > Decimal(2**63) / UNITS[raw_unit]:
        raise ValueError(f"Value outside supported range: {value!r}")
    if raw_unit == "count" and number != number.to_integral_value():
        raise ValueError(f"Count must be an integer: {value!r}")
    return number


def canonical_value(number, raw_unit):
    if number is None:
        return None, "missing"
    rounded = int((number * UNITS[raw_unit]).to_integral_value(rounding=ROUND_HALF_UP))
    if not -(2**63) <= rounded < 2**63:
        raise ValueError("Rounded value outside signed 64-bit range")
    return rounded, "warning" if number < 0 else "verified"


def parse_value(value, raw_unit):
    return canonical_value(parse_decimal(value, raw_unit), raw_unit)


def validate_totals(values, total, raw_unit, location):
    if total is None or any(value is None for value in values):
        return False
    difference = abs(sum(values) - total) * UNITS[raw_unit]
    tolerance = 0 if raw_unit == "count" else Decimal("0.01")
    if difference > tolerance:
        raise ValueError(f"{location}: reported subtotal differs from its constituent rows by {difference} {raw_unit.split()[-1]}")
    return True


def reviewed_warnings(report):
    warnings = report.get("warnings", [])
    if not isinstance(warnings, list) or any(
        not isinstance(warning, str) or not warning.strip() for warning in warnings
    ):
        raise ValueError(f"{report.get('filename', 'Report')}: warnings must be a list of nonempty strings")
    return warnings


def title_period(title):
    """Return the period ID named by a listing title such as '...: Ashwin, 2083 (as on ...)', or None."""
    match = re.search(r":\s*([A-Za-z]+),\s*([0-9]{4})\b", title)
    if not match or match[1].lower() not in TITLE_MONTHS:
        return None
    month = TITLE_MONTHS[match[1].lower()]
    # Baishakh to Ashar fall in the second BS calendar year of a fiscal year.
    return f"{int(match[2]) - (month >= 10)}-{month:02}"


def extract_report(sheet, source_id):
    if clean(sheet["A3"].value) != "जीवन बीमा ब्यवसाय गर्ने बीमकहरुको विवरण":
        raise ValueError("A3: expected the conventional life insurer section")
    units = [cell for cell in sheet[3][1:] if cell.value is not None]
    if len(units) != 1 or clean(units[0].value) != "रकम रु. लाखमा":
        raise ValueError("Row 3: expected the official lakh NPR unit label")
    fiscal = [cell for cell in sheet[2] if cell.value is not None]
    fiscal_match = re.fullmatch(r"आ\.व\. ([0-9]{4})/([0-9]{2,3})", clean(fiscal[0].value)) if len(fiscal) == 1 else None
    if not fiscal_match:
        raise ValueError("Row 2: expected an official fiscal year label")
    start_year = int(fiscal_match[1])
    if int(fiscal_match[2]) != (start_year + 1) % 100:
        raise ValueError("Row 2: the fiscal year must span adjacent BS years")
    month_match = re.fullmatch(r"(.+) महिनाको", clean(sheet["C4"].value))
    if not month_match or month_match[1] not in MONTHS:
        raise ValueError("C4: unknown Nepali monthly group heading")
    month, name = MONTHS[month_match[1]]
    period = {
        "id": f"{start_year}-{month:02}",
        "fiscal_year_bs": f"{start_year}/{(start_year + 1) % 100:02}",
        "month_bs": month,
        "original_label": f"{name} {start_year + (month >= 10)}",
        "granularity": "month",
    }
    if clean(sheet["A4"].value) != "क्र.सं." or clean(sheet["B4"].value) != "बीमक":
        raise ValueError("A4:B4: expected serial number and insurer headings")
    columns = MONTHLY_HEADERS.copy()
    if clean(sheet["H5"].value) == "कुल सक्रिय रहेको बीमालेखको संख्या":
        if not clean(sheet["H4"].value).startswith(f"{month_match[1]} मसान्तसम्मको"):
            raise ValueError("H4: expected a month-end heading for the active-policy stock")
        columns["H"] = ("कुल सक्रिय रहेको बीमालेखको संख्या", "active_policies", "count", "stock")
    for col, (heading, _, _, _) in columns.items():
        if clean(sheet[f"{col}5"].value) != heading:
            raise ValueError(f"{col}5: expected {heading!r}")
    if clean(sheet["A20"].value) != "जम्मा (क)":
        raise ValueError("A20: expected official conventional life subtotal")

    insurers = {}
    for row in range(6, 20):
        alias = clean(sheet[f"B{row}"].value)
        if clean(sheet[f"A{row}"].value) != str(row - 5) or alias not in INSURERS:
            raise ValueError(f"A{row}:B{row}: unrecognized conventional life insurer row {alias!r}")
        insurer_id, canonical_name = INSURERS[alias]
        if insurer_id in insurers:
            raise ValueError(f"B{row}: duplicate insurer alias {alias!r}")
        insurers[insurer_id] = {"id": insurer_id, "canonical_name": canonical_name, "segment": "life"}

    facts = []
    warnings = [SCOPE_WARNING]
    for col, (_, metric, raw_unit, kind) in columns.items():
        values = []
        for row, insurer_id in enumerate([*insurers, None], start=6):
            cell = sheet[f"{col}{row}"]
            try:
                numeric = parse_decimal(cell.value, raw_unit)
                value, quality = canonical_value(numeric, raw_unit)
            except (ValueError, ArithmeticError) as error:
                raise ValueError(f"{cell.coordinate}: {error}") from error
            values.append(numeric)
            if quality == "warning":
                warnings.append(f"{cell.coordinate}: negative reported value, possible revision")
            facts.append({
                "insurer_id": insurer_id,
                "period_id": period["id"],
                "metric_key": metric,
                "value": value,
                "unit": "count" if raw_unit == "count" else "NPR",
                "measurement_kind": kind,
                "source_id": source_id,
                "sheet_or_page": sheet.title,
                "cell_or_row": cell.coordinate,
                "raw_value": "" if cell.value is None else str(cell.value),
                "raw_unit": raw_unit,
                "quality_status": quality,
                "scope": "life",
            })
        if not validate_totals(values[:-1], values[-1], raw_unit, f"{col}20"):
            warnings.append(f"{col}20: subtotal reconciliation skipped because a source cell is missing")

    return period, insurers, facts, warnings


def read_workbook(path, report_title, source_id):
    """Validate one official workbook against the reviewed layout and its listing title, and extract its facts.

    Returns (period, insurers, facts, warnings, sheet) where sheet holds the worksheet name and bounds.
    """
    validate_xlsx(path)
    book = load_workbook(path, data_only=True, keep_links=False)
    try:
        if len(book.worksheets) != 1:
            raise ValueError("expected a single reviewed worksheet")
        worksheet = book.worksheets[0]
        period, insurers, facts, warnings = extract_report(worksheet, source_id)
        if title_period(report_title) != period["id"]:
            raise ValueError(f"listing title and worksheet disagree for {period['original_label']}")
        return period, insurers, facts, warnings, {"worksheet": worksheet.title, "sheet_dimensions": worksheet.dimensions}
    except ValueError as error:
        raise ValueError(f"{path.name} ({book.active.title}): {error}") from error
    finally:
        book.close()


def normalize(manifest, raw_dir):
    reports = manifest.get("reports")
    if manifest.get("schema_version") != 1 or not isinstance(reports, list) or not reports:
        raise ValueError("Expected a schema_version 1 manifest with at least one report")
    staging = {"schema_version": 1, "sources": [], "periods": [], "insurers": [], "facts": []}
    sources, periods, insurers, versions = set(), {}, {}, set()
    for report in reports:
        filename, expected_hash = report["filename"], report["sha256"]
        path = raw_dir / filename
        url_name = urlsplit(report["source_url"]).path.rsplit("/", 1)[-1]
        if (
            not official_workbook(report["source_url"])
            or url_name != filename
            or filename != Path(filename).name
            or filename != path.name
            or path.parent != raw_dir
            or path.suffix.lower() != ".xlsx"
        ):
            raise ValueError(f"{filename}: expected simple XLSX filename matching an official NIA URL")
        if not re.fullmatch(r"[0-9a-f]{64}", expected_hash) or sha256(path.read_bytes()).hexdigest() != expected_hash:
            raise ValueError(f"{filename}: SHA-256 does not match the manifest")
        if expected_hash in sources:
            raise ValueError(f"{filename}: duplicate source hash")
        if not isinstance(report["version"], int) or isinstance(report["version"], bool) or report["version"] < 1:
            raise ValueError(f"{filename}: version must be a positive integer")
        if not re.fullmatch(r"[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z", report["retrieved_at"]):
            raise ValueError(f"{filename}: retrieval timestamp must have RFC3339 UTC format")
        datetime.fromisoformat(report["retrieved_at"])
        period, report_insurers, facts, warnings, _ = read_workbook(path, report["report_title"], expected_hash)

        version_key = (period["id"], report["version"])
        if version_key in versions:
            raise ValueError(f"{filename}: duplicate period and source version {version_key}")
        if "period_id" in report and report["period_id"] != period["id"]:
            raise ValueError(f"{filename}: manifest period does not match worksheet period {period['id']}")
        versions.add(version_key)
        sources.add(expected_hash)
        periods[period["id"]] = period
        insurers.update(report_insurers)
        staging["sources"].append({
            **{key: report[key] for key in ("source_url", "report_title", "retrieved_at", "sha256", "filename", "version")},
            "id": expected_hash, "scope": "life", "parser_version": PARSER_VERSION,
            "warnings": [*warnings, *reviewed_warnings(report)],
        })
        staging["facts"].extend(facts)

    staging["periods"] = [periods[key] for key in sorted(periods)]
    staging["insurers"] = [insurers[key] for key in sorted(insurers)]
    return staging


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--manifest", type=Path, default=Path("data/raw/manifest.json"))
    parser.add_argument("--raw-dir", type=Path, default=Path("data/raw"))
    parser.add_argument("--output", type=Path, default=Path("data/staging/facts.json"))
    args = parser.parse_args()
    try:
        manifest = json.loads(args.manifest.read_text(encoding="utf-8-sig"))
        staging = normalize(manifest, args.raw_dir)
        write_json(args.output, staging)
    except (OSError, ValueError, KeyError, TypeError, InvalidFileException, ArithmeticError) as error:
        parser.exit(1, f"Normalization failed: {error}\n")
    print(f"Wrote {len(staging['facts'])} facts across {len(staging['periods'])} periods to {args.output}")


if __name__ == "__main__":
    main()
