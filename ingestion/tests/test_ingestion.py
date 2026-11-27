from decimal import Decimal
from hashlib import sha256
import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

from openpyxl import Workbook

from ingestion.fetch import discover_links, fetch
from ingestion.normalize import validate_totals, parse_value, normalize, reviewed_warnings


class FetchTest(unittest.TestCase):
    def test_discovers_only_life_xlsx_on_official_host(self):
        html = """
          <span class="text-primary-main">Monthly life &amp; micro life insurance business: Ashwin, 2083</span>
          <span class="p text-primary-main fw-500 mb-0">Download</span>
          <a href="https://other.example/A.xlsx">wrong host</a>
          <a href="/Admin/images/InsurerStatistics/Files/A.xlsx">Excel</a>
          <span class="text-primary-main">Monthly non life insurance business: Ashwin, 2083</span>
          <a href="/Admin/images/InsurerStatistics/Files/B.xlsx">Excel</a>
        """
        self.assertEqual(discover_links(html), {
            "https://www.nia.gov.np/Admin/images/InsurerStatistics/Files/A.xlsx":
            "Monthly life & micro life insurance business: Ashwin, 2083",
        })

    def test_cached_fetch_preserves_previous_acquisition_timestamp_and_refreshes_warnings(self):
        with tempfile.TemporaryDirectory() as directory:
            output = Path(directory)
            workbook = output / "report.xlsx"
            Workbook().save(workbook)
            content_type = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
            pinned = {
                "filename": workbook.name,
                "sha256": sha256(workbook.read_bytes()).hexdigest(),
                "source_url": "https://www.nia.gov.np/Admin/images/InsurerStatistics/Files/report.xlsx",
                "report_title": "Monthly life & micro life insurance business: Ashwin, 2083",
                "retrieved_at": "2026-11-27T13:15:00Z",
                "warnings": ["Current warning"],
            }
            prior = {
                **pinned,
                "retrieved_at": "2026-11-28T14:16:00Z",
                "http_status": 200,
                "byte_size": workbook.stat().st_size,
                "content_type": content_type,
                "warnings": ["Older warning"],
            }
            manifest = output / "manifest.json"
            manifest.write_text(json.dumps({"schema_version": 1, "reports": [prior]}), encoding="utf-8")
            with patch("ingestion.fetch.download", side_effect=[(b"User-agent: *\nDisallow:", "text/plain"), (b"", "text/html")]), patch("ingestion.fetch.time.sleep"):
                fetch({"schema_version": 1, "reports": [pinned]}, output)
            saved, = json.loads(manifest.read_text(encoding="utf-8"))["reports"]
            self.assertEqual(saved["retrieved_at"], prior["retrieved_at"])
            self.assertEqual(saved["content_type"], content_type)
            self.assertEqual(saved["warnings"], pinned["warnings"])


class NormalizeTest(unittest.TestCase):
    def test_nepali_lakh_and_rounding(self):
        self.assertEqual(parse_value("१,२३४.५६७८९५", "lakh NPR"), (123456790, "verified"))

    def test_keeps_zero_distinct_from_missing(self):
        self.assertEqual(parse_value("-", "count"), (None, "missing"))
        self.assertEqual(parse_value("०", "count"), (0, "verified"))

    def test_flags_negative_revision(self):
        self.assertEqual(parse_value("−१.५", "lakh NPR"), (-150000, "warning"))

    def test_preserves_reviewed_source_warnings(self):
        warning = "Reported month and change in year-to-date premium differ."
        self.assertEqual(reviewed_warnings({"warnings": [warning]}), [warning])

    def test_rejects_a_malformed_reviewed_warning(self):
        with self.assertRaisesRegex(ValueError, "warnings"):
            reviewed_warnings({"warnings": "A warning must be a list item."})

    def test_bad_unit_or_invalid_count_is_rejected(self):
        for value, unit in [(1, "percent"), ("1.5", "count"), ("12,34,56", "lakh NPR")]:
            with self.subTest(value=value, unit=unit), self.assertRaises(ValueError):
                parse_value(value, unit)

    def test_reconciliation_detects_unexplained_discrepancy(self):
        with self.assertRaisesRegex(ValueError, "E20"):
            validate_totals([Decimal("2"), Decimal("3")], Decimal("6"), "lakh NPR", "E20")

    def test_reconciliation_skips_with_explicit_missingness(self):
        self.assertFalse(validate_totals([None, Decimal("3")], Decimal("3"), "lakh NPR", "E20"))

    def test_hash_mismatch_fails_before_workbook_is_read(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / "book.xlsx").write_bytes(b"not the expected bytes")
            manifest = {"schema_version": 1, "reports": [{
                "filename": "book.xlsx", "sha256": "a" * 64,
                "source_url": "https://www.nia.gov.np/Admin/images/InsurerStatistics/Files/book.xlsx",
                "retrieved_at": "2026-11-27T13:15:00Z", "version": 1,
                "report_title": "Monthly life & micro life insurance business: Ashwin, 2083",
            }]}
            with self.assertRaisesRegex(ValueError, "SHA-256"):
                normalize(manifest, root)

    def test_workbook_requires_verified_header(self):
        from ingestion.normalize import extract_report
        book = Workbook()
        book.active["A3"] = "Unexpected title"
        with self.assertRaisesRegex(ValueError, "A3"):
            extract_report(book.active, "a" * 64)
