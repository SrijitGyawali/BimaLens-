"""Watch the NIA listing for new monthly life reports and add the ones that pass validation to the manifest.

A report is a candidate when its listing title names a period later than the newest pinned report, or
when it is a new file for a period that is already pinned (an official revision). Older reports in the
listing are outside the dataset and are ignored. Each candidate is downloaded, checked as a real XLSX
file, and parsed by the same adapter the import uses, so a changed layout or an unexplained subtotal
fails loudly instead of entering the data. Only the manifest changes; a person reviews it before merging.
"""

import argparse
from hashlib import sha256
import json
import os
from pathlib import Path
import sys
import time
from urllib.parse import urlsplit

if __package__:
    from .fetch import AGENT, LISTING, download, open_listing, store_workbook, utc_now, write_json
    from .normalize import read_workbook, title_period
else:
    from fetch import AGENT, LISTING, download, open_listing, store_workbook, utc_now, write_json
    from normalize import read_workbook, title_period


def find_candidates(entries, manifest):
    """Return (period_id, url, title) for listing links that are newer than the manifest or revise a pinned period."""
    reports = manifest["reports"]
    known_urls = {report["source_url"] for report in reports}
    pinned_periods = {report["period_id"] for report in reports}
    latest = max(pinned_periods, default="")
    candidates = []
    for url, title in entries.items():
        period = title_period(title)
        if url in known_urls or period is None:
            continue
        if period > latest or period in pinned_periods:
            candidates.append((period, url, title))
    return sorted(candidates)


def group_npr(value):
    """Nepali digit grouping, e.g. 16980601515 -> 16,98,06,01,515."""
    digits = str(value)
    head, tail = digits[:-3], digits[-3:]
    groups = []
    while len(head) > 2:
        groups.insert(0, head[-2:])
        head = head[:-2]
    return ",".join(([head] if head else []) + groups + [tail])


def market_total(facts, metric):
    for fact in facts:
        if fact["insurer_id"] is None and fact["metric_key"] == metric:
            return fact["value"]
    return None


def watch(manifest, raw_dir, listing=None):
    """Add validated new reports to the manifest in place. Returns (added entries, notes for the summary)."""
    entries, rules, delay = listing or open_listing()
    raw_dir.mkdir(parents=True, exist_ok=True)
    known_hashes = {report["sha256"] for report in manifest["reports"]}
    added, notes = [], []
    for period, url, title in find_candidates(entries, manifest):
        if not rules.can_fetch(AGENT, url):
            raise ValueError(f"{url}: blocked by robots.txt")
        time.sleep(delay)
        data, content_type = download(url)
        digest = sha256(data).hexdigest()
        if digest in known_hashes:
            notes.append(f"{title}: same bytes as an already pinned report, skipped.")
            continue
        path = raw_dir / urlsplit(url).path.rsplit("/", 1)[-1]
        store_workbook(data, path)
        parsed_period, insurers, facts, warnings, sheet = read_workbook(path, title, digest)
        versions = [report["version"] for report in manifest["reports"] if report["period_id"] == parsed_period["id"]]
        entry = {
            "report_title": title,
            "source_url": url,
            "filename": path.name,
            "retrieved_at": utc_now(),
            "http_status": 200,
            "content_type": content_type,
            "byte_size": len(data),
            "sha256": digest,
            "period_id": parsed_period["id"],
            "version": max(versions, default=0) + 1,
            "worksheet": sheet["worksheet"],
            "sheet_dimensions": sheet["sheet_dimensions"],
            "workbook_signature": data[:4].hex(),
        }
        manifest["reports"].append(entry)
        known_hashes.add(digest)
        added.append({**entry, "insurers": len(insurers), "facts": len(facts), "warnings": warnings,
                      "gross_premium": market_total(facts, "gross_premium"),
                      "policies_issued": market_total(facts, "policies_issued")})
    # Keep the newest report first, matching the reviewed manifest.
    manifest["reports"].sort(key=lambda report: (report["period_id"], report["version"]), reverse=True)
    return added, notes


def summary(added, notes):
    """Markdown for the pull request body and the workflow summary."""
    if not added:
        lines = [f"No new monthly life reports on the [NIA listing]({LISTING})."]
        return "\n".join(lines + [f"- {note}" for note in notes]) + "\n"
    lines = [
        "## New NIA monthly life report" + ("s" if len(added) > 1 else ""),
        "",
        f"Found on the [official NIA listing]({LISTING}) by the scheduled report watcher.",
        "",
        "| Period | Report | Version | Gross premium | Policies issued | Insurers |",
        "| --- | --- | --- | --- | --- | --- |",
    ]
    for entry in added:
        premium = "unavailable" if entry["gross_premium"] is None else "NPR " + group_npr(entry["gross_premium"])
        policies = "unavailable" if entry["policies_issued"] is None else group_npr(entry["policies_issued"])
        lines.append(f"| {entry['period_id']} | [{entry['report_title']}]({entry['source_url']}) | {entry['version']} | {premium} | {policies} | {entry['insurers']} |")
    lines += [
        "",
        "### Checks that passed",
        "",
        "- Downloaded from the official listing, respecting robots.txt; the file is a real XLSX workbook.",
        "- Parsed by the same adapter as the import: section, unit, fiscal-year and column headings matched, and every insurer row matched a reviewed insurer name.",
        "- Insurer rows reconcile to the official subtotal (row 20) for every imported column.",
        "- The listing title and the worksheet name the same fiscal month.",
        "",
    ]
    for entry in added:
        lines.append(f"**{entry['period_id']}**: SHA-256 `{entry['sha256']}`, {entry['facts']} facts, worksheet `{entry['worksheet']}`")
        for warning in entry["warnings"]:
            lines.append(f"- Note: {warning}")
        if entry["version"] > 1:
            lines.append(f"- **Revision:** this replaces version {entry['version'] - 1} of {entry['period_id']}. Compare both workbooks before merging.")
        lines.append("")
    lines += [
        "### Before merging",
        "",
        "Open the workbook link and spot-check the subtotal in cell E20. After merging, run "
        "`python ingestion/fetch.py`, `python ingestion/normalize.py` and the import, then restart the API.",
    ]
    lines += [f"- {note}" for note in notes]
    return "\n".join(lines) + "\n"


def main():
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--manifest", type=Path, default=Path("docs/source-manifest.json"))
    parser.add_argument("--raw-dir", type=Path, default=Path("data/raw"))
    parser.add_argument("--summary", type=Path, help="write a Markdown summary here")
    args = parser.parse_args()
    try:
        manifest = json.loads(args.manifest.read_text(encoding="utf-8-sig"))
        added, notes = watch(manifest, args.raw_dir)
        if added:
            write_json(args.manifest, manifest)
    except (OSError, ValueError, KeyError) as error:
        parser.exit(1, f"Watch failed: {error}\n")
    text = summary(added, notes)
    sys.stdout.reconfigure(errors="replace")  # a Windows console cannot print every title character
    print(text)
    if args.summary:
        args.summary.write_text(text, encoding="utf-8")
    if "GITHUB_OUTPUT" in os.environ:
        # Period IDs are validated YYYY-MM strings, so they are safe in branch names and shell steps.
        with open(os.environ["GITHUB_OUTPUT"], "a", encoding="utf-8") as output:
            output.write(f"new_reports={len(added)}\n")
            output.write(f"periods={'_'.join(entry['period_id'] for entry in added)}\n")


if __name__ == "__main__":
    main()
