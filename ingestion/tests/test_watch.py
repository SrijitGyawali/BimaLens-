from hashlib import sha256
from io import BytesIO
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch
from urllib.robotparser import RobotFileParser

from openpyxl import Workbook

from ingestion.normalize import INSURERS, MONTHLY_HEADERS, title_period
from ingestion.watch import find_candidates, group_npr, summary, watch

FILES = "https://www.nia.gov.np/Admin/images/InsurerStatistics/Files/"
KARTIK = "Monthly life & micro life insurance business: Kartik, 2083 (as on Mid. Nov., 2026)"
TYPE = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"


def nia_workbook(month_heading="कार्तिक महिनाको", fiscal="आ.व. 2083/84"):
    """Bytes of a workbook in the reviewed NIA layout whose insurer rows reconcile to row 20."""
    book = Workbook()
    sheet = book.active
    sheet.title = "Life Kartik"
    sheet["I2"] = fiscal
    sheet["A3"] = "जीवन बीमा ब्यवसाय गर्ने बीमकहरुको विवरण"
    sheet["J3"] = "रकम रु. लाखमा"
    sheet["A4"], sheet["B4"], sheet["C4"] = "क्र.सं.", "बीमक", month_heading
    for column, (heading, *_) in MONTHLY_HEADERS.items():
        sheet[f"{column}5"] = heading
    multipliers = {"C": 1, "D": 2, "E": 3, "F": 10}  # first-year + renewal = gross
    for index, alias in enumerate(INSURERS, start=1):
        sheet[f"A{index + 5}"], sheet[f"B{index + 5}"] = index, alias
        for column, factor in multipliers.items():
            sheet[f"{column}{index + 5}"] = index * factor
    sheet["A20"] = "जम्मा (क)"
    for column, factor in multipliers.items():
        sheet[f"{column}20"] = factor * sum(range(1, len(INSURERS) + 1))
    buffer = BytesIO()
    book.save(buffer)
    return buffer.getvalue()


def pinned(period, url, version=1):
    return {"period_id": period, "source_url": url, "version": version, "sha256": period.replace("-", "") * 8,
            "report_title": "pinned", "filename": url.rsplit("/", 1)[-1]}


def allow_all():
    rules = RobotFileParser()
    rules.parse(["User-agent: *", "Disallow:"])
    return rules


class TitleTest(unittest.TestCase):
    def test_reads_fiscal_period_from_listing_titles(self):
        self.assertEqual(title_period("Monthly life & micro life insurance business: Ashwin, 2083 (as on Mid. Oct., 2026)"), "2083-03")
        # Baishakh to Ashar belong to the fiscal year that started in the previous BS year.
        self.assertEqual(title_period("Monthly life & micro life insurance business: Baishakh, 2082 (as on Mid. May, 2025)"), "2081-10")
        self.assertEqual(title_period("Monthly life & micro life insurance business: Ashar, 2083"), "2082-12")
        self.assertIsNone(title_period("Monthly life & micro life insurance business: Annual review"))


class CandidateTest(unittest.TestCase):
    def test_selects_newer_reports_and_revisions_but_not_older_history(self):
        manifest = {"reports": [pinned("2083-03", FILES + "ashwin.xlsx"), pinned("2083-02", FILES + "bhadra.xlsx")]}
        entries = {
            FILES + "ashwin.xlsx": "Monthly life & micro life insurance business: Ashwin, 2083",  # already pinned
            FILES + "kartik.xlsx": KARTIK,  # newer
            FILES + "bhadra-v2.xlsx": "Monthly life & micro life insurance business: Bhadra, 2083",  # revision
            FILES + "poush.xlsx": "Monthly life & micro life insurance business: Poush, 2081",  # older history
            FILES + "odd.xlsx": "Monthly life & micro life insurance business: Special note",  # unparseable
        }
        self.assertEqual(find_candidates(entries, manifest), [
            ("2083-02", FILES + "bhadra-v2.xlsx", entries[FILES + "bhadra-v2.xlsx"]),
            ("2083-04", FILES + "kartik.xlsx", KARTIK),
        ])


class WatchTest(unittest.TestCase):
    def run_watch(self, manifest, entries, data):
        with tempfile.TemporaryDirectory() as directory, \
                patch("ingestion.watch.download", return_value=(data, TYPE)), patch("ingestion.watch.time.sleep"):
            added, notes = watch(manifest, Path(directory), listing=(entries, allow_all(), 0))
            files = sorted(path.name for path in Path(directory).iterdir())
        return added, notes, files

    def test_adds_a_validated_new_report_newest_first(self):
        manifest = {"reports": [pinned("2083-03", FILES + "ashwin.xlsx")]}
        data = nia_workbook()
        added, notes, files = self.run_watch(manifest, {FILES + "kartik.xlsx": KARTIK}, data)
        entry, = added
        self.assertEqual(notes, [])
        self.assertEqual(files, ["kartik.xlsx"])
        self.assertEqual((entry["period_id"], entry["version"], entry["sha256"]), ("2083-04", 1, sha256(data).hexdigest()))
        self.assertEqual((entry["worksheet"], entry["workbook_signature"], entry["insurers"]), ("Life Kartik", "504b0304", 14))
        self.assertEqual(entry["gross_premium"], 3 * 105 * 100_000)  # lakh converted to NPR
        self.assertEqual([report["period_id"] for report in manifest["reports"]], ["2083-04", "2083-03"])
        self.assertNotIn("insurers", manifest["reports"][0], "summary-only fields must not enter the manifest")
        text = summary(added, notes)
        self.assertIn("NPR 3,15,00,000", text)
        self.assertIn(FILES + "kartik.xlsx", text)

    def test_revision_gets_the_next_version(self):
        manifest = {"reports": [pinned("2083-04", FILES + "kartik.xlsx")]}
        added, _, _ = self.run_watch(manifest, {FILES + "kartik-v2.xlsx": KARTIK}, nia_workbook())
        self.assertEqual(added[0]["version"], 2)
        self.assertIn("Revision", summary(added, []))

    def test_changed_layout_fails_without_touching_the_manifest(self):
        manifest = {"reports": [pinned("2083-03", FILES + "ashwin.xlsx")]}
        with self.assertRaisesRegex(ValueError, "C4"):
            self.run_watch(manifest, {FILES + "kartik.xlsx": KARTIK}, nia_workbook(month_heading="unexpected"))
        self.assertEqual(len(manifest["reports"]), 1)

    def test_title_and_worksheet_must_name_the_same_month(self):
        manifest = {"reports": [pinned("2083-03", FILES + "ashwin.xlsx")]}
        mangsir = "Monthly life & micro life insurance business: Mangsir, 2083"
        with self.assertRaisesRegex(ValueError, "disagree"):
            self.run_watch(manifest, {FILES + "mangsir.xlsx": mangsir}, nia_workbook())

    def test_same_bytes_under_a_new_url_are_skipped(self):
        data = nia_workbook()
        manifest = {"reports": [{**pinned("2083-04", FILES + "kartik.xlsx"), "sha256": sha256(data).hexdigest()}]}
        added, notes, files = self.run_watch(manifest, {FILES + "kartik-copy.xlsx": KARTIK}, data)
        self.assertEqual((added, files, len(manifest["reports"])), ([], [], 1))
        self.assertIn("same bytes", notes[0])

    def test_nothing_new(self):
        manifest = {"reports": [pinned("2083-03", FILES + "ashwin.xlsx")]}
        added, notes, _ = self.run_watch(manifest, {}, b"")
        self.assertEqual(added, [])
        self.assertIn("No new monthly life reports", summary(added, notes))

    def test_nepali_grouping(self):
        self.assertEqual([group_npr(v) for v in (515, 1234, 16980601515)], ["515", "1,234", "16,98,06,01,515"])
